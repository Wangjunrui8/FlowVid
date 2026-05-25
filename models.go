package main

import "time"

type User struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
}

type Project struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	OwnerID   string    `json:"ownerId"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type NodeParams struct {
	Prompt string `json:"prompt"`
}

type Node struct {
	ID     string     `json:"id"`
	Type   string     `json:"type"`
	Title  string     `json:"title"`
	X      float64    `json:"x"`
	Y      float64    `json:"y"`
	Width  float64    `json:"width"`
	Height float64    `json:"height"`
	Params NodeParams `json:"params"`
	Locked bool       `json:"locked"`
}

type Edge struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
}

type Canvas struct {
	ProjectID string    `json:"projectId"`
	Nodes     []Node    `json:"nodes"`
	Edges     []Edge    `json:"edges"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Asset struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"projectId"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	URL         string    `json:"url"`
	StoragePath string    `json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
}

type TaskStatus string

const (
	TaskQueued    TaskStatus = "queued"
	TaskRunning   TaskStatus = "running"
	TaskSuccess   TaskStatus = "success"
	TaskError     TaskStatus = "error"
	TaskCancelled TaskStatus = "cancelled"
)

type TaskInput struct {
	NodeID       string   `json:"nodeId"`
	NodeType     string   `json:"nodeType"`
	Prompt       string   `json:"prompt"`
	Dependencies []string `json:"dependencies"`
}

type TaskOutput struct {
	Summary  string `json:"summary"`
	MediaURL string `json:"mediaUrl,omitempty"`
}

type Task struct {
	ID          string      `json:"id"`
	ProjectID   string      `json:"projectId"`
	NodeID      string      `json:"nodeId"`
	Status      TaskStatus  `json:"status"`
	Input       TaskInput   `json:"input"`
	Output      *TaskOutput `json:"output,omitempty"`
	Attempts    int         `json:"attempts"`
	MaxAttempts int         `json:"maxAttempts"`
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   time.Time   `json:"updatedAt"`
}
