package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Server struct {
	store       *Store
	runner      *TaskRunner
	router      *Router
	objectStore *ObjectStore
}

var errWorkflowCycle = errors.New("workflow has cycle")

func NewServer() (*Server, error) {
	dbPath := os.Getenv("FLOWVID_DB_PATH")
	if dbPath == "" {
		dbPath = "data/flowvid.db"
	}
	assetDir := os.Getenv("FLOWVID_ASSET_DIR")
	if assetDir == "" {
		assetDir = "data/assets"
	}
	store, err := NewStore(dbPath, 8*time.Second)
	if err != nil {
		return nil, err
	}
	objectStore, err := NewObjectStore(assetDir)
	if err != nil {
		return nil, err
	}
	aiHub := NewAIHub()
	return &Server{
		store:       store,
		objectStore: objectStore,
		runner:      NewTaskRunner(store, aiHub, objectStore),
		router:      NewRouter(),
	}, nil
}

func (s *Server) Routes() http.Handler {
	r := s.router
	r.Handle(http.MethodGet, "/health", s.handleHealth)

	r.Handle(http.MethodPost, "/users", s.handleUsers)
	r.Handle(http.MethodGet, "/users", s.handleUsers)
	r.Handle(http.MethodGet, "/users/{id}", s.handleUser)

	r.Handle(http.MethodPost, "/projects", s.handleProjects)
	r.Handle(http.MethodGet, "/projects", s.handleProjects)
	r.Handle(http.MethodGet, "/projects/{id}", s.handleProject)

	r.Handle(http.MethodGet, "/projects/{id}/canvas", s.handleCanvas)
	r.Handle(http.MethodPut, "/projects/{id}/canvas", s.handleCanvas)
	r.Handle(http.MethodGet, "/projects/{id}/workflow", s.handleWorkflow)

	r.Handle(http.MethodPost, "/projects/{id}/assets", s.handleAssets)
	r.Handle(http.MethodGet, "/assets/{id}", s.handleAsset)
	r.Handle(http.MethodGet, "/assets/{id}/file", s.handleAssetFile)

	r.Handle(http.MethodPost, "/projects/{id}/tasks/run", s.handleRunTasks)
	r.Handle(http.MethodGet, "/projects/{id}/tasks", s.handleProjectTasks)
	r.Handle(http.MethodGet, "/tasks/{id}", s.handleTask)
	r.Handle(http.MethodPatch, "/tasks/{id}/status", s.handleTaskStatus)
	r.Handle(http.MethodPost, "/tasks/{id}/retry", s.handleTaskRetry)

	return r
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request, _ map[string]string) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request, _ map[string]string) {
	if r.Method == http.MethodGet {
		users, err := s.store.ListUsers()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, users)
		return
	}

	var payload struct {
		Name string `json:"name"`
		Role string `json:"role"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if payload.Name == "" {
		writeError(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	if payload.Role == "" {
		payload.Role = "creator"
	}
	user, err := s.store.CreateUser(payload.Name, payload.Role)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, user)
}

func (s *Server) handleUser(w http.ResponseWriter, _ *http.Request, params map[string]string) {
	user, ok, err := s.store.GetUser(params["id"])
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("user not found"))
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) handleProjects(w http.ResponseWriter, r *http.Request, _ map[string]string) {
	if r.Method == http.MethodGet {
		projects, err := s.store.ListProjects()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, projects)
		return
	}
	var payload struct {
		Name    string `json:"name"`
		OwnerID string `json:"ownerId"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if payload.Name == "" || payload.OwnerID == "" {
		writeError(w, http.StatusBadRequest, errors.New("name and ownerId are required"))
		return
	}
	project, err := s.store.CreateProject(payload.Name, payload.OwnerID)
	if err != nil {
		if err.Error() == "owner not found" {
			writeError(w, http.StatusBadRequest, err)
		} else {
			writeError(w, http.StatusInternalServerError, err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, project)
}

func (s *Server) handleProject(w http.ResponseWriter, _ *http.Request, params map[string]string) {
	project, ok, err := s.store.GetProject(params["id"])
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("project not found"))
		return
	}
	writeJSON(w, http.StatusOK, project)
}

func (s *Server) handleCanvas(w http.ResponseWriter, r *http.Request, params map[string]string) {
	projectID := params["id"]
	if r.Method == http.MethodGet {
		canvas, ok, err := s.store.GetCanvas(projectID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		if !ok {
			writeError(w, http.StatusNotFound, errors.New("project not found"))
			return
		}
		writeJSON(w, http.StatusOK, canvas)
		return
	}

	project, ok, err := s.store.GetProject(projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("project not found"))
		return
	}
	if !requireOwner(w, r, project) {
		return
	}

	var payload struct {
		Nodes []Node `json:"nodes"`
		Edges []Edge `json:"edges"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	canvas, err := s.store.UpdateCanvas(projectID, payload.Nodes, payload.Edges)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, canvas)
}

func (s *Server) handleWorkflow(w http.ResponseWriter, r *http.Request, params map[string]string) {
	_ = r
	canvas, ok, err := s.store.GetCanvas(params["id"])
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("project not found"))
		return
	}
	order, err := topoSort(canvas.Nodes, canvas.Edges)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"order": order,
		"nodes": canvas.Nodes,
		"edges": canvas.Edges,
	})
}

func (s *Server) handleAssets(w http.ResponseWriter, r *http.Request, params map[string]string) {
	projectID := params["id"]
	project, ok, err := s.store.GetProject(projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("project not found"))
		return
	}
	if !requireOwner(w, r, project) {
		return
	}
	var payload struct {
		Name          string `json:"name"`
		Type          string `json:"type"`
		URL           string `json:"url"`
		ContentBase64 string `json:"contentBase64"`
		FileName      string `json:"fileName"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if payload.Name == "" || payload.Type == "" {
		writeError(w, http.StatusBadRequest, errors.New("name and type are required"))
		return
	}
	if payload.ContentBase64 == "" && payload.URL == "" {
		writeError(w, http.StatusBadRequest, errors.New("contentBase64 or url is required"))
		return
	}

	if payload.ContentBase64 != "" {
		contentBase64 := payload.ContentBase64
		if strings.HasPrefix(contentBase64, "data:") {
			if idx := strings.Index(contentBase64, ","); idx != -1 {
				contentBase64 = contentBase64[idx+1:]
			}
		}
		content, err := base64.StdEncoding.DecodeString(contentBase64)
		if err != nil {
			writeError(w, http.StatusBadRequest, errors.New("invalid base64 content"))
			return
		}
		assetID := newID("asset")
		ext := resolveExtension(payload.FileName, payload.Type)
		storagePath, url, err := s.objectStore.Save(projectID, assetID, ext, content)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		asset, err := s.store.CreateAsset(Asset{
			ID:          assetID,
			ProjectID:   projectID,
			Name:        payload.Name,
			Type:        payload.Type,
			URL:         url,
			StoragePath: storagePath,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusCreated, asset)
		return
	}

	asset, err := s.store.CreateAsset(Asset{
		ProjectID: projectID,
		Name:      payload.Name,
		Type:      payload.Type,
		URL:       payload.URL,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, asset)
}

func (s *Server) handleAsset(w http.ResponseWriter, _ *http.Request, params map[string]string) {
	asset, ok, err := s.store.GetAsset(params["id"])
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("asset not found"))
		return
	}
	writeJSON(w, http.StatusOK, asset)
}

func (s *Server) handleAssetFile(w http.ResponseWriter, r *http.Request, params map[string]string) {
	asset, ok, err := s.store.GetAsset(params["id"])
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok || asset.StoragePath == "" {
		writeError(w, http.StatusNotFound, errors.New("asset file not found"))
		return
	}
	file, err := s.objectStore.Open(asset.StoragePath)
	if err != nil {
		writeError(w, http.StatusNotFound, errors.New("asset file not found"))
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Disposition", "inline; filename="+info.Name())
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (s *Server) handleRunTasks(w http.ResponseWriter, r *http.Request, params map[string]string) {
	projectID := params["id"]
	project, ok, err := s.store.GetProject(projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("project not found"))
		return
	}
	if !requireOwner(w, r, project) {
		return
	}

	var payload struct {
		NodeIDs  []string `json:"nodeIds"`
		Simulate *bool    `json:"simulate"`
	}
	if err := decodeJSON(r, &payload); err != nil && err != http.ErrBodyNotAllowed {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	canvas, ok, err := s.store.GetCanvas(projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("canvas not found"))
		return
	}

	tasks, err := s.createTasks(projectID, canvas, payload.NodeIDs)
	if err != nil {
		if errors.Is(err, errWorkflowCycle) {
			writeError(w, http.StatusConflict, err)
		} else {
			writeError(w, http.StatusInternalServerError, err)
		}
		return
	}
	simulate := true
	if payload.Simulate != nil {
		simulate = *payload.Simulate
	}
	if simulate {
		for _, task := range tasks {
			s.runner.Enqueue(task.ID)
		}
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"tasks": tasks,
	})
}

func (s *Server) handleProjectTasks(w http.ResponseWriter, _ *http.Request, params map[string]string) {
	projectID := params["id"]
	if _, ok, err := s.store.GetProject(projectID); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	} else if !ok {
		writeError(w, http.StatusNotFound, errors.New("project not found"))
		return
	}
	tasks, err := s.store.ListTasks(projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (s *Server) handleTask(w http.ResponseWriter, _ *http.Request, params map[string]string) {
	task, ok, err := s.store.GetTask(params["id"])
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("task not found"))
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleTaskStatus(w http.ResponseWriter, r *http.Request, params map[string]string) {
	task, ok, err := s.store.GetTask(params["id"])
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("task not found"))
		return
	}
	var payload struct {
		Status   TaskStatus `json:"status"`
		Summary  string     `json:"summary"`
		MediaURL string     `json:"mediaUrl"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	task.Status = payload.Status
	if payload.Summary != "" || payload.MediaURL != "" {
		task.Output = &TaskOutput{
			Summary:  payload.Summary,
			MediaURL: payload.MediaURL,
		}
	}
	task.UpdatedAt = time.Now()
	if err := s.store.UpdateTask(task); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleTaskRetry(w http.ResponseWriter, r *http.Request, params map[string]string) {
	task, ok, err := s.store.GetTask(params["id"])
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("task not found"))
		return
	}
	project, ok, err := s.store.GetProject(task.ProjectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("project not found"))
		return
	}
	if !requireOwner(w, r, project) {
		return
	}
	task.Status = TaskQueued
	task.Output = nil
	task.UpdatedAt = time.Now()
	if err := s.store.UpdateTask(task); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.runner.Enqueue(task.ID)
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) createTasks(projectID string, canvas Canvas, targetIDs []string) ([]Task, error) {
	targetSet := make(map[string]bool)
	if len(targetIDs) == 0 {
		for _, node := range canvas.Nodes {
			targetSet[node.ID] = true
		}
	} else {
		for _, id := range targetIDs {
			targetSet[id] = true
		}
	}

	filteredNodes := make([]Node, 0)
	for _, node := range canvas.Nodes {
		if targetSet[node.ID] {
			filteredNodes = append(filteredNodes, node)
		}
	}

	filteredEdges := make([]Edge, 0)
	for _, edge := range canvas.Edges {
		if targetSet[edge.From] && targetSet[edge.To] {
			filteredEdges = append(filteredEdges, edge)
		}
	}

	order, err := topoSort(filteredNodes, filteredEdges)
	if err != nil {
		return nil, err
	}

	nodeMap := make(map[string]Node)
	for _, node := range filteredNodes {
		nodeMap[node.ID] = node
	}

	depMap := make(map[string][]string)
	for _, edge := range filteredEdges {
		depMap[edge.To] = append(depMap[edge.To], edge.From)
	}

	taskIDs := make(map[string]string)
	tasks := make([]Task, 0, len(order))
	for _, nodeID := range order {
		node, ok := nodeMap[nodeID]
		if !ok {
			continue
		}
		depTasks := make([]string, 0)
		for _, depNode := range depMap[nodeID] {
			if taskID, ok := taskIDs[depNode]; ok {
				depTasks = append(depTasks, taskID)
			}
		}
		task := Task{
			ID:        newID("task"),
			ProjectID: projectID,
			NodeID:    node.ID,
			Status:    TaskQueued,
			Input: TaskInput{
				NodeID:       node.ID,
				NodeType:     node.Type,
				Prompt:       node.Params.Prompt,
				Dependencies: depTasks,
			},
			Attempts:    0,
			MaxAttempts: 2,
			CreatedAt:   time.Now(),
			UpdatedAt:   time.Now(),
		}
		saved, err := s.store.AddTask(task)
		if err != nil {
			return nil, err
		}
		task = saved
		taskIDs[node.ID] = task.ID
		tasks = append(tasks, task)
	}
	return tasks, nil
}

func topoSort(nodes []Node, edges []Edge) ([]string, error) {
	if len(nodes) == 0 {
		return []string{}, nil
	}
	inDegree := make(map[string]int)
	adj := make(map[string][]string)
	for _, node := range nodes {
		inDegree[node.ID] = 0
	}
	for _, edge := range edges {
		if _, ok := inDegree[edge.From]; !ok {
			continue
		}
		if _, ok := inDegree[edge.To]; !ok {
			continue
		}
		adj[edge.From] = append(adj[edge.From], edge.To)
		inDegree[edge.To]++
	}
	queue := make([]string, 0)
	for id, degree := range inDegree {
		if degree == 0 {
			queue = append(queue, id)
		}
	}

	order := make([]string, 0, len(nodes))
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		order = append(order, id)
		for _, next := range adj[id] {
			inDegree[next]--
			if inDegree[next] == 0 {
				queue = append(queue, next)
			}
		}
	}

	if len(order) != len(inDegree) {
		return nil, errWorkflowCycle
	}
	return order, nil
}

func requireOwner(w http.ResponseWriter, r *http.Request, project Project) bool {
	userID := r.Header.Get("X-User-Id")
	if userID == "" {
		writeError(w, http.StatusUnauthorized, errors.New("missing X-User-Id header"))
		return false
	}
	if userID != project.OwnerID {
		writeError(w, http.StatusForbidden, errors.New("no permission for this project"))
		return false
	}
	return true
}

func decodeJSON(r *http.Request, target any) error {
	if r.Body == nil {
		return http.ErrBodyNotAllowed
	}
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func resolveExtension(fileName, assetType string) string {
	ext := strings.TrimSpace(filepath.Ext(fileName))
	if ext != "" {
		return ext
	}
	assetType = strings.ToLower(assetType)
	if strings.Contains(assetType, "/") {
		if exts, err := mime.ExtensionsByType(assetType); err == nil && len(exts) > 0 {
			return exts[0]
		}
	}
	switch assetType {
	case "image":
		return ".png"
	case "video":
		return ".mp4"
	case "audio":
		return ".wav"
	default:
		return ".bin"
	}
}
