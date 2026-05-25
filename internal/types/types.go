package types

import (
	"encoding/json"
	"time"
)

type App struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Service struct {
	ID        string    `json:"id"`
	AppID     string    `json:"app_id"`
	AppName   string    `json:"app_name"`
	Name      string    `json:"name"`
	Port      int       `json:"port"`
	Protocol  string    `json:"protocol"`
	Internal  bool      `json:"internal"`
	Domain    string    `json:"domain,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Environment struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type DeploymentStatus string

const (
	DeploymentPending    DeploymentStatus = "pending"
	DeploymentBuilding   DeploymentStatus = "building"
	Deploying            DeploymentStatus = "deploying"
	DeploymentActive     DeploymentStatus = "active"
	DeploymentFailed     DeploymentStatus = "failed"
	DeploymentRolledBack DeploymentStatus = "rolled_back"
)

type Deployment struct {
	ID             string           `json:"id"`
	AppID          string           `json:"app_id"`
	AppName        string           `json:"app_name"`
	EnvironmentID  string           `json:"environment_id"`
	EnvironmentName string          `json:"environment_name"`
	Image          string           `json:"image"`
	Version        string           `json:"version"`
	Status         DeploymentStatus `json:"status"`
	Config         json.RawMessage  `json:"config,omitempty"`
	ContainerID    string           `json:"container_id,omitempty"`
	RollbackFromID string           `json:"rollback_from_id,omitempty"`
	CreatedAt      time.Time        `json:"created_at"`
	StartedAt      *time.Time       `json:"started_at,omitempty"`
	CompletedAt    *time.Time       `json:"completed_at,omitempty"`
}

type Secret struct {
	ID            string    `json:"id"`
	AppID         string    `json:"app_id"`
	AppName       string    `json:"app_name"`
	EnvironmentID string    `json:"environment_id"`
	EnvironmentName string   `json:"environment_name"`
	Name          string    `json:"name"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type SecretValue struct {
	Secret
	Value string `json:"value"`
}

type OperationType string

const (
	OpDeploy   OperationType = "deploy"
	OpRollback OperationType = "rollback"
	OpRestart  OperationType = "restart"
	OpPromote  OperationType = "promote"
	OpStop     OperationType = "stop"
)

type OperationStatus string

const (
	OpPending    OperationStatus = "pending"
	OpRunning    OperationStatus = "running"
	OpSucceeded  OperationStatus = "succeeded"
	OpFailed     OperationStatus = "failed"
	OpCancelled  OperationStatus = "cancelled"
)

type Operation struct {
	ID           string          `json:"id"`
	Type         OperationType   `json:"type"`
	ResourceType string          `json:"resource_type"`
	ResourceID   string          `json:"resource_id"`
	Status       OperationStatus `json:"status"`
	Params       json.RawMessage `json:"params,omitempty"`
	Log          string          `json:"log,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	CompletedAt  *time.Time      `json:"completed_at,omitempty"`
}

type Policy struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Rules     json.RawMessage `json:"rules"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

type DeployParams struct {
	Image   string `json:"image"`
	Version string `json:"version,omitempty"`
	Env     string `json:"env,omitempty"`
}

type RollbackParams struct {
	DeploymentID string `json:"deployment_id"`
}

type DeployConfig struct {
	Command     []string          `json:"command,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	Ports       []PortConfig      `json:"ports,omitempty"`
	HealthCheck *HealthCheck      `json:"health_check,omitempty"`
	Resources   *Resources        `json:"resources,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
}

type PortConfig struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
}

type HealthCheck struct {
	Type     string `json:"type"`
	Path     string `json:"path,omitempty"`
	Port     int    `json:"port,omitempty"`
	Interval int    `json:"interval,omitempty"`
	Timeout  int    `json:"timeout,omitempty"`
	Retries  int    `json:"retries,omitempty"`
}

type Resources struct {
	Memory int64 `json:"memory"`
	CPU    int64 `json:"cpu"`
}

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return e.Message
}

var (
	ErrNotFound      = &Error{Code: "NOT_FOUND", Message: "resource not found"}
	ErrAlreadyExists = &Error{Code: "ALREADY_EXISTS", Message: "resource already exists"}
	ErrInvalidInput  = &Error{Code: "INVALID_INPUT", Message: "invalid input"}
	ErrInternal      = &Error{Code: "INTERNAL", Message: "internal error"}
)
