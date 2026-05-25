package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"
)

var idCounter atomic.Int64

func newID(prefix string) string {
	seq := idCounter.Add(1)
	return prefix + "_" + time.Now().Format("20060102150405") + "_" + itoa(seq)
}

func itoa(value int64) string {
	if value == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for value > 0 {
		pos--
		buf[pos] = byte('0' + value%10)
		value /= 10
	}
	return string(buf[pos:])
}

type canvasCacheEntry struct {
	value     Canvas
	updatedAt time.Time
}

type taskCacheEntry struct {
	value     Task
	updatedAt time.Time
}

type Store struct {
	db          *sql.DB
	mu          sync.RWMutex
	canvasCache map[string]canvasCacheEntry
	taskCache   map[string]taskCacheEntry
	cacheTTL    time.Duration
}

func NewStore(dbPath string, cacheTTL time.Duration) (*Store, error) {
	if cacheTTL == 0 {
		cacheTTL = 5 * time.Second
	}
	if err := ensureParentDir(dbPath); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	if err := initSchema(db); err != nil {
		return nil, err
	}
	return &Store{
		db:          db,
		canvasCache: make(map[string]canvasCacheEntry),
		taskCache:   make(map[string]taskCacheEntry),
		cacheTTL:    cacheTTL,
	}, nil
}

func ensureParentDir(path string) error {
	dir := filepath.Dir(path)
	if dir == "." {
		return nil
	}
	return os.MkdirAll(dir, 0o755)
}

func initSchema(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			role TEXT NOT NULL,
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS projects (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			owner_id TEXT NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS canvases (
			project_id TEXT PRIMARY KEY,
			nodes_json TEXT NOT NULL,
			edges_json TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS assets (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			name TEXT NOT NULL,
			type TEXT NOT NULL,
			url TEXT NOT NULL,
			storage_path TEXT,
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS tasks (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			node_id TEXT NOT NULL,
			status TEXT NOT NULL,
			input_json TEXT NOT NULL,
			output_json TEXT,
			attempts INTEGER NOT NULL,
			max_attempts INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_tasks_project ON tasks(project_id);`,
		`CREATE INDEX IF NOT EXISTS idx_assets_project ON assets(project_id);`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return t
}

func (s *Store) CreateUser(name, role string) (User, error) {
	user := User{
		ID:        newID("user"),
		Name:      name,
		Role:      role,
		CreatedAt: time.Now(),
	}
	_, err := s.db.Exec(
		`INSERT INTO users (id, name, role, created_at) VALUES (?, ?, ?, ?)`,
		user.ID,
		user.Name,
		user.Role,
		formatTime(user.CreatedAt),
	)
	return user, err
}

func (s *Store) GetUser(id string) (User, bool, error) {
	row := s.db.QueryRow(`SELECT id, name, role, created_at FROM users WHERE id = ?`, id)
	var user User
	var created string
	if err := row.Scan(&user.ID, &user.Name, &user.Role, &created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, false, nil
		}
		return User{}, false, err
	}
	user.CreatedAt = parseTime(created)
	return user, true, nil
}

func (s *Store) ListUsers() ([]User, error) {
	rows, err := s.db.Query(`SELECT id, name, role, created_at FROM users ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := make([]User, 0)
	for rows.Next() {
		var user User
		var created string
		if err := rows.Scan(&user.ID, &user.Name, &user.Role, &created); err != nil {
			return nil, err
		}
		user.CreatedAt = parseTime(created)
		users = append(users, user)
	}
	return users, rows.Err()
}

func (s *Store) CreateProject(name, ownerID string) (Project, error) {
	if _, ok, err := s.GetUser(ownerID); err != nil {
		return Project{}, err
	} else if !ok {
		return Project{}, errors.New("owner not found")
	}
	project := Project{
		ID:        newID("proj"),
		Name:      name,
		OwnerID:   ownerID,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	_, err := s.db.Exec(
		`INSERT INTO projects (id, name, owner_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		project.ID,
		project.Name,
		project.OwnerID,
		formatTime(project.CreatedAt),
		formatTime(project.UpdatedAt),
	)
	if err != nil {
		return Project{}, err
	}
	emptyNodes, _ := json.Marshal([]Node{})
	emptyEdges, _ := json.Marshal([]Edge{})
	_, err = s.db.Exec(
		`INSERT INTO canvases (project_id, nodes_json, edges_json, updated_at) VALUES (?, ?, ?, ?)`,
		project.ID,
		string(emptyNodes),
		string(emptyEdges),
		formatTime(time.Now()),
	)
	if err != nil {
		return Project{}, err
	}
	return project, nil
}

func (s *Store) GetProject(id string) (Project, bool, error) {
	row := s.db.QueryRow(`SELECT id, name, owner_id, created_at, updated_at FROM projects WHERE id = ?`, id)
	var project Project
	var created, updated string
	if err := row.Scan(&project.ID, &project.Name, &project.OwnerID, &created, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Project{}, false, nil
		}
		return Project{}, false, err
	}
	project.CreatedAt = parseTime(created)
	project.UpdatedAt = parseTime(updated)
	return project, true, nil
}

func (s *Store) ListProjects() ([]Project, error) {
	rows, err := s.db.Query(`SELECT id, name, owner_id, created_at, updated_at FROM projects ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	projects := make([]Project, 0)
	for rows.Next() {
		var project Project
		var created, updated string
		if err := rows.Scan(&project.ID, &project.Name, &project.OwnerID, &created, &updated); err != nil {
			return nil, err
		}
		project.CreatedAt = parseTime(created)
		project.UpdatedAt = parseTime(updated)
		projects = append(projects, project)
	}
	return projects, rows.Err()
}

func (s *Store) UpdateCanvas(projectID string, nodes []Node, edges []Edge) (Canvas, error) {
	if _, ok, err := s.GetProject(projectID); err != nil {
		return Canvas{}, err
	} else if !ok {
		return Canvas{}, errors.New("project not found")
	}
	nodesJSON, err := json.Marshal(nodes)
	if err != nil {
		return Canvas{}, err
	}
	edgesJSON, err := json.Marshal(edges)
	if err != nil {
		return Canvas{}, err
	}
	updatedAt := time.Now()
	_, err = s.db.Exec(
		`INSERT INTO canvases (project_id, nodes_json, edges_json, updated_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(project_id) DO UPDATE SET nodes_json = excluded.nodes_json, edges_json = excluded.edges_json, updated_at = excluded.updated_at`,
		projectID,
		string(nodesJSON),
		string(edgesJSON),
		formatTime(updatedAt),
	)
	if err != nil {
		return Canvas{}, err
	}
	if _, err := s.db.Exec(`UPDATE projects SET updated_at = ? WHERE id = ?`, formatTime(updatedAt), projectID); err != nil {
		return Canvas{}, err
	}
	canvas := Canvas{
		ProjectID: projectID,
		Nodes:     nodes,
		Edges:     edges,
		UpdatedAt: updatedAt,
	}
	s.mu.Lock()
	s.canvasCache[projectID] = canvasCacheEntry{value: canvas, updatedAt: time.Now()}
	s.mu.Unlock()
	return canvas, nil
}

func (s *Store) GetCanvas(projectID string) (Canvas, bool, error) {
	s.mu.RLock()
	entry, ok := s.canvasCache[projectID]
	s.mu.RUnlock()
	if ok && time.Since(entry.updatedAt) < s.cacheTTL {
		return entry.value, true, nil
	}
	row := s.db.QueryRow(`SELECT nodes_json, edges_json, updated_at FROM canvases WHERE project_id = ?`, projectID)
	var nodesJSON, edgesJSON, updated string
	if err := row.Scan(&nodesJSON, &edgesJSON, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Canvas{}, false, nil
		}
		return Canvas{}, false, err
	}
	var nodes []Node
	var edges []Edge
	if err := json.Unmarshal([]byte(nodesJSON), &nodes); err != nil {
		return Canvas{}, false, err
	}
	if err := json.Unmarshal([]byte(edgesJSON), &edges); err != nil {
		return Canvas{}, false, err
	}
	canvas := Canvas{
		ProjectID: projectID,
		Nodes:     nodes,
		Edges:     edges,
		UpdatedAt: parseTime(updated),
	}
	s.mu.Lock()
	s.canvasCache[projectID] = canvasCacheEntry{value: canvas, updatedAt: time.Now()}
	s.mu.Unlock()
	return canvas, true, nil
}

func (s *Store) CreateAsset(asset Asset) (Asset, error) {
	if _, ok, err := s.GetProject(asset.ProjectID); err != nil {
		return Asset{}, err
	} else if !ok {
		return Asset{}, errors.New("project not found")
	}
	if asset.ID == "" {
		asset.ID = newID("asset")
	}
	asset.CreatedAt = time.Now()
	_, err := s.db.Exec(
		`INSERT INTO assets (id, project_id, name, type, url, storage_path, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		asset.ID,
		asset.ProjectID,
		asset.Name,
		asset.Type,
		asset.URL,
		asset.StoragePath,
		formatTime(asset.CreatedAt),
	)
	return asset, err
}

func (s *Store) GetAsset(id string) (Asset, bool, error) {
	row := s.db.QueryRow(`SELECT id, project_id, name, type, url, storage_path, created_at FROM assets WHERE id = ?`, id)
	var asset Asset
	var created string
	if err := row.Scan(&asset.ID, &asset.ProjectID, &asset.Name, &asset.Type, &asset.URL, &asset.StoragePath, &created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Asset{}, false, nil
		}
		return Asset{}, false, err
	}
	asset.CreatedAt = parseTime(created)
	return asset, true, nil
}

func (s *Store) AddTask(task Task) (Task, error) {
	if task.ID == "" {
		task.ID = newID("task")
	}
	if task.MaxAttempts == 0 {
		task.MaxAttempts = 2
	}
	inputJSON, err := json.Marshal(task.Input)
	if err != nil {
		return Task{}, err
	}
	var outputJSON sql.NullString
	if task.Output != nil {
		data, err := json.Marshal(task.Output)
		if err != nil {
			return Task{}, err
		}
		outputJSON = sql.NullString{String: string(data), Valid: true}
	}
	_, err = s.db.Exec(
		`INSERT INTO tasks (id, project_id, node_id, status, input_json, output_json, attempts, max_attempts, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		task.ID,
		task.ProjectID,
		task.NodeID,
		string(task.Status),
		string(inputJSON),
		outputJSON,
		task.Attempts,
		task.MaxAttempts,
		formatTime(task.CreatedAt),
		formatTime(task.UpdatedAt),
	)
	if err != nil {
		return Task{}, err
	}
	s.mu.Lock()
	s.taskCache[task.ID] = taskCacheEntry{value: task, updatedAt: time.Now()}
	s.mu.Unlock()
	return task, nil
}

func (s *Store) GetTask(id string) (Task, bool, error) {
	s.mu.RLock()
	entry, ok := s.taskCache[id]
	s.mu.RUnlock()
	if ok && time.Since(entry.updatedAt) < s.cacheTTL {
		return entry.value, true, nil
	}
	row := s.db.QueryRow(`SELECT id, project_id, node_id, status, input_json, output_json, attempts, max_attempts, created_at, updated_at FROM tasks WHERE id = ?`, id)
	task, err := scanTask(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Task{}, false, nil
		}
		return Task{}, false, err
	}
	s.mu.Lock()
	s.taskCache[id] = taskCacheEntry{value: task, updatedAt: time.Now()}
	s.mu.Unlock()
	return task, true, nil
}

func (s *Store) UpdateTask(task Task) error {
	inputJSON, err := json.Marshal(task.Input)
	if err != nil {
		return err
	}
	var outputJSON sql.NullString
	if task.Output != nil {
		data, err := json.Marshal(task.Output)
		if err != nil {
			return err
		}
		outputJSON = sql.NullString{String: string(data), Valid: true}
	}
	_, err = s.db.Exec(
		`UPDATE tasks SET status = ?, input_json = ?, output_json = ?, attempts = ?, max_attempts = ?, updated_at = ? WHERE id = ?`,
		string(task.Status),
		string(inputJSON),
		outputJSON,
		task.Attempts,
		task.MaxAttempts,
		formatTime(task.UpdatedAt),
		task.ID,
	)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.taskCache[task.ID] = taskCacheEntry{value: task, updatedAt: time.Now()}
	s.mu.Unlock()
	return nil
}

func (s *Store) ListTasks(projectID string) ([]Task, error) {
	rows, err := s.db.Query(
		`SELECT id, project_id, node_id, status, input_json, output_json, attempts, max_attempts, created_at, updated_at FROM tasks WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := make([]Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

type taskScanner interface {
	Scan(dest ...any) error
}

func scanTask(row taskScanner) (Task, error) {
	var task Task
	var status string
	var inputJSON string
	var outputJSON sql.NullString
	var created, updated string
	if err := row.Scan(
		&task.ID,
		&task.ProjectID,
		&task.NodeID,
		&status,
		&inputJSON,
		&outputJSON,
		&task.Attempts,
		&task.MaxAttempts,
		&created,
		&updated,
	); err != nil {
		return Task{}, err
	}
	task.Status = TaskStatus(status)
	if err := json.Unmarshal([]byte(inputJSON), &task.Input); err != nil {
		return Task{}, err
	}
	if outputJSON.Valid {
		var output TaskOutput
		if err := json.Unmarshal([]byte(outputJSON.String), &output); err != nil {
			return Task{}, err
		}
		task.Output = &output
	}
	task.CreatedAt = parseTime(created)
	task.UpdatedAt = parseTime(updated)
	return task, nil
}
