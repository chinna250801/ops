package state

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ops/runtime/internal/types"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type appRow struct {
	ID          string
	Name        string
	Description string
	CreatedAt   string
	UpdatedAt   string
}

type envRow struct {
	ID        string
	Name      string
	CreatedAt string
}

type svcRow struct {
	ID        string
	AppID     string
	AppName   string
	Name      string
	Port      int
	Protocol  string
	Internal  int
	Domain    string
	CreatedAt string
}

type deployRow struct {
	ID             string
	AppID          string
	AppName        string
	EnvironmentID  string
	EnvironmentName string
	Image          string
	Version        string
	Status         string
	Config         string
	ContainerID    string
	RollbackFromID string
	CreatedAt      string
	StartedAt      *string
	CompletedAt    *string
}

type secretRow struct {
	ID              string
	AppID           string
	AppName         string
	EnvironmentID   string
	EnvironmentName string
	Name            string
	CreatedAt       string
	UpdatedAt       string
}

type opRow struct {
	ID           string
	Type         string
	ResourceType string
	ResourceID   string
	Status       string
	Params       string
	Log          string
	CreatedAt    string
	CompletedAt  *string
}

func New(dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS apps (
		id TEXT PRIMARY KEY,
		name TEXT UNIQUE NOT NULL,
		description TEXT DEFAULT '',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS environments (
		id TEXT PRIMARY KEY,
		name TEXT UNIQUE NOT NULL,
		created_at TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS services (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
		app_name TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL,
		port INTEGER NOT NULL,
		protocol TEXT NOT NULL DEFAULT 'http',
		internal INTEGER NOT NULL DEFAULT 0,
		domain TEXT DEFAULT '',
		created_at TEXT NOT NULL,
		UNIQUE(app_id, name)
	);

	CREATE TABLE IF NOT EXISTS deployments (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
		app_name TEXT NOT NULL DEFAULT '',
		environment_id TEXT NOT NULL REFERENCES environments(id),
		environment_name TEXT NOT NULL DEFAULT '',
		image TEXT NOT NULL,
		version TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',
		config TEXT DEFAULT '{}',
		container_id TEXT DEFAULT '',
		rollback_from_id TEXT DEFAULT '',
		created_at TEXT NOT NULL,
		started_at TEXT,
		completed_at TEXT
	);

	CREATE INDEX IF NOT EXISTS idx_deployments_app_env ON deployments(app_id, environment_id);

	CREATE TABLE IF NOT EXISTS secrets (
		id TEXT PRIMARY KEY,
		app_id TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
		app_name TEXT NOT NULL DEFAULT '',
		environment_id TEXT NOT NULL REFERENCES environments(id),
		environment_name TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL,
		encrypted_value BLOB NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL,
		UNIQUE(app_id, environment_id, name)
	);

	CREATE TABLE IF NOT EXISTS operations (
		id TEXT PRIMARY KEY,
		type TEXT NOT NULL,
		resource_type TEXT NOT NULL,
		resource_id TEXT NOT NULL,
		status TEXT NOT NULL DEFAULT 'pending',
		params TEXT DEFAULT '{}',
		log TEXT DEFAULT '',
		created_at TEXT NOT NULL,
		completed_at TEXT
	);

	CREATE INDEX IF NOT EXISTS idx_operations_resource ON operations(resource_type, resource_id);

	CREATE TABLE IF NOT EXISTS policies (
		id TEXT PRIMARY KEY,
		name TEXT UNIQUE NOT NULL,
		rules TEXT NOT NULL DEFAULT '{}',
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);

	INSERT OR IGNORE INTO environments (id, name, created_at) VALUES ('env_prod', 'production', datetime('now'));
	INSERT OR IGNORE INTO environments (id, name, created_at) VALUES ('env_staging', 'staging', datetime('now'));
	INSERT OR IGNORE INTO environments (id, name, created_at) VALUES ('env_dev', 'development', datetime('now'));
	`
	_, err := s.db.Exec(schema)
	return err
}

func parseTime(s string) (time.Time, error) {
	return time.Parse(time.RFC3339, s)
}

func newID() string {
	b := make([]byte, 16)
	for i := range b {
		b[i] = byte(i + 1)
	}
	h, _ := time.Now().UTC().MarshalBinary()
	_ = h
	return fmt.Sprintf("%x", time.Now().UnixNano())
}

func (s *Store) CreateApp(ctx context.Context, app *types.App) error {
	app.ID = newID()
	app.CreatedAt = time.Now().UTC()
	app.UpdatedAt = app.CreatedAt
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO apps (id, name, description, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		app.ID, app.Name, app.Description, app.CreatedAt.Format(time.RFC3339), app.UpdatedAt.Format(time.RFC3339))
	if err != nil {
		if isConstraintError(err) {
			return types.ErrAlreadyExists
		}
		return fmt.Errorf("insert app: %w", err)
	}
	return nil
}

func (s *Store) GetApp(ctx context.Context, name string) (*types.App, error) {
	var row appRow
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, description, created_at, updated_at FROM apps WHERE name = ?`, name).
		Scan(&row.ID, &row.Name, &row.Description, &row.CreatedAt, &row.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, types.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get app: %w", err)
	}
	ca, _ := parseTime(row.CreatedAt)
	ua, _ := parseTime(row.UpdatedAt)
	return &types.App{
		ID: row.ID, Name: row.Name, Description: row.Description,
		CreatedAt: ca, UpdatedAt: ua,
	}, nil
}

func (s *Store) ListApps(ctx context.Context) ([]*types.App, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, description, created_at, updated_at FROM apps ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list apps: %w", err)
	}
	defer rows.Close()
	var apps []*types.App
	for rows.Next() {
		var r appRow
		if err := rows.Scan(&r.ID, &r.Name, &r.Description, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan app: %w", err)
		}
		ca, _ := parseTime(r.CreatedAt)
		ua, _ := parseTime(r.UpdatedAt)
		apps = append(apps, &types.App{
			ID: r.ID, Name: r.Name, Description: r.Description,
			CreatedAt: ca, UpdatedAt: ua,
		})
	}
	return apps, rows.Err()
}

func (s *Store) UpdateApp(ctx context.Context, app *types.App) error {
	app.UpdatedAt = time.Now().UTC()
	res, err := s.db.ExecContext(ctx,
		`UPDATE apps SET description = ?, updated_at = ? WHERE name = ?`,
		app.Description, app.UpdatedAt.Format(time.RFC3339), app.Name)
	if err != nil {
		return fmt.Errorf("update app: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return types.ErrNotFound
	}
	return nil
}

func (s *Store) DeleteApp(ctx context.Context, name string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM apps WHERE name = ?`, name)
	if err != nil {
		return fmt.Errorf("delete app: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return types.ErrNotFound
	}
	return nil
}

func (s *Store) CreateEnvironment(ctx context.Context, env *types.Environment) error {
	env.ID = newID()
	env.CreatedAt = time.Now().UTC()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO environments (id, name, created_at) VALUES (?, ?, ?)`,
		env.ID, env.Name, env.CreatedAt.Format(time.RFC3339))
	if err != nil {
		if isConstraintError(err) {
			return types.ErrAlreadyExists
		}
		return fmt.Errorf("insert env: %w", err)
	}
	return nil
}

func (s *Store) GetEnvironment(ctx context.Context, name string) (*types.Environment, error) {
	var r envRow
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, created_at FROM environments WHERE name = ?`, name).
		Scan(&r.ID, &r.Name, &r.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, types.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get env: %w", err)
	}
	ca, _ := parseTime(r.CreatedAt)
	return &types.Environment{ID: r.ID, Name: r.Name, CreatedAt: ca}, nil
}

func (s *Store) ListEnvironments(ctx context.Context) ([]*types.Environment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, created_at FROM environments ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list envs: %w", err)
	}
	defer rows.Close()
	var envs []*types.Environment
	for rows.Next() {
		var r envRow
		if err := rows.Scan(&r.ID, &r.Name, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan env: %w", err)
		}
		ca, _ := parseTime(r.CreatedAt)
		envs = append(envs, &types.Environment{ID: r.ID, Name: r.Name, CreatedAt: ca})
	}
	return envs, rows.Err()
}

func (s *Store) DeleteEnvironment(ctx context.Context, name string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM environments WHERE name = ?`, name)
	if err != nil {
		return fmt.Errorf("delete env: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return types.ErrNotFound
	}
	return nil
}

func (s *Store) CreateService(ctx context.Context, svc *types.Service) error {
	svc.ID = newID()
	svc.CreatedAt = time.Now().UTC()
	in := 0
	if svc.Internal {
		in = 1
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO services (id, app_id, app_name, name, port, protocol, internal, domain, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		svc.ID, svc.AppID, svc.AppName, svc.Name, svc.Port, svc.Protocol, in, svc.Domain, svc.CreatedAt.Format(time.RFC3339))
	if err != nil {
		if isConstraintError(err) {
			return types.ErrAlreadyExists
		}
		return fmt.Errorf("insert service: %w", err)
	}
	return nil
}

func (s *Store) GetService(ctx context.Context, appID, serviceID string) (*types.Service, error) {
	var r svcRow
	err := s.db.QueryRowContext(ctx,
		`SELECT id, app_id, app_name, name, port, protocol, internal, domain, created_at FROM services WHERE app_id = ? AND id = ?`,
		appID, serviceID).Scan(&r.ID, &r.AppID, &r.AppName, &r.Name, &r.Port, &r.Protocol, &r.Internal, &r.Domain, &r.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, types.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get service: %w", err)
	}
	ca, _ := parseTime(r.CreatedAt)
	return &types.Service{
		ID: r.ID, AppID: r.AppID, AppName: r.AppName, Name: r.Name,
		Port: r.Port, Protocol: r.Protocol, Internal: r.Internal == 1,
		Domain: r.Domain, CreatedAt: ca,
	}, nil
}

func (s *Store) ListServices(ctx context.Context, appID string) ([]*types.Service, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, app_id, app_name, name, port, protocol, internal, domain, created_at FROM services WHERE app_id = ? ORDER BY name`,
		appID)
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	defer rows.Close()
	var svcs []*types.Service
	for rows.Next() {
		var r svcRow
		if err := rows.Scan(&r.ID, &r.AppID, &r.AppName, &r.Name, &r.Port, &r.Protocol, &r.Internal, &r.Domain, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan service: %w", err)
		}
		ca, _ := parseTime(r.CreatedAt)
		svcs = append(svcs, &types.Service{
			ID: r.ID, AppID: r.AppID, AppName: r.AppName, Name: r.Name,
			Port: r.Port, Protocol: r.Protocol, Internal: r.Internal == 1,
			Domain: r.Domain, CreatedAt: ca,
		})
	}
	return svcs, rows.Err()
}

func (s *Store) DeleteService(ctx context.Context, appID, serviceID string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM services WHERE app_id = ? AND id = ?`, appID, serviceID)
	if err != nil {
		return fmt.Errorf("delete service: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return types.ErrNotFound
	}
	return nil
}

func (s *Store) CreateDeployment(ctx context.Context, d *types.Deployment) error {
	d.ID = newID()
	d.CreatedAt = time.Now().UTC()
	config := d.Config
	if config == nil {
		config = json.RawMessage("{}")
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO deployments (id, app_id, app_name, environment_id, environment_name, image, version, status, config, container_id, rollback_from_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		d.ID, d.AppID, d.AppName, d.EnvironmentID, d.EnvironmentName, d.Image, d.Version, d.Status, string(config), d.ContainerID, d.RollbackFromID, d.CreatedAt.Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("insert deployment: %w", err)
	}
	return nil
}

func (s *Store) GetDeployment(ctx context.Context, id string) (*types.Deployment, error) {
	var r deployRow
	err := s.db.QueryRowContext(ctx,
		`SELECT id, app_id, app_name, environment_id, environment_name, image, version, status, config, container_id, rollback_from_id, created_at, started_at, completed_at FROM deployments WHERE id = ?`, id).
		Scan(&r.ID, &r.AppID, &r.AppName, &r.EnvironmentID, &r.EnvironmentName, &r.Image, &r.Version, &r.Status, &r.Config, &r.ContainerID, &r.RollbackFromID, &r.CreatedAt, &r.StartedAt, &r.CompletedAt)
	if err == sql.ErrNoRows {
		return nil, types.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get deployment: %w", err)
	}
	return scanDeployment(r)
}

func (s *Store) ListDeployments(ctx context.Context, appID string) ([]*types.Deployment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, app_id, app_name, environment_id, environment_name, image, version, status, config, container_id, rollback_from_id, created_at, started_at, completed_at FROM deployments WHERE app_id = ? ORDER BY created_at DESC`, appID)
	if err != nil {
		return nil, fmt.Errorf("list deployments: %w", err)
	}
	defer rows.Close()
	var deploys []*types.Deployment
	for rows.Next() {
		var r deployRow
		if err := rows.Scan(&r.ID, &r.AppID, &r.AppName, &r.EnvironmentID, &r.EnvironmentName, &r.Image, &r.Version, &r.Status, &r.Config, &r.ContainerID, &r.RollbackFromID, &r.CreatedAt, &r.StartedAt, &r.CompletedAt); err != nil {
			return nil, fmt.Errorf("scan deployment: %w", err)
		}
		d, err := scanDeployment(r)
		if err != nil {
			return nil, err
		}
		deploys = append(deploys, d)
	}
	return deploys, rows.Err()
}

func (s *Store) ListDeploymentsByEnv(ctx context.Context, appID, envID string) ([]*types.Deployment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, app_id, app_name, environment_id, environment_name, image, version, status, config, container_id, rollback_from_id, created_at, started_at, completed_at FROM deployments WHERE app_id = ? AND environment_id = ? ORDER BY created_at DESC`, appID, envID)
	if err != nil {
		return nil, fmt.Errorf("list deployments: %w", err)
	}
	defer rows.Close()
	var deploys []*types.Deployment
	for rows.Next() {
		var r deployRow
		if err := rows.Scan(&r.ID, &r.AppID, &r.AppName, &r.EnvironmentID, &r.EnvironmentName, &r.Image, &r.Version, &r.Status, &r.Config, &r.ContainerID, &r.RollbackFromID, &r.CreatedAt, &r.StartedAt, &r.CompletedAt); err != nil {
			return nil, fmt.Errorf("scan deployment: %w", err)
		}
		d, err := scanDeployment(r)
		if err != nil {
			return nil, err
		}
		deploys = append(deploys, d)
	}
	return deploys, rows.Err()
}

func (s *Store) UpdateDeployment(ctx context.Context, d *types.Deployment) error {
	var started, completed *string
	if d.StartedAt != nil {
		v := d.StartedAt.Format(time.RFC3339)
		started = &v
	}
	if d.CompletedAt != nil {
		v := d.CompletedAt.Format(time.RFC3339)
		completed = &v
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE deployments SET status = ?, container_id = ?, started_at = ?, completed_at = ? WHERE id = ?`,
		d.Status, d.ContainerID, started, completed, d.ID)
	if err != nil {
		return fmt.Errorf("update deployment: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return types.ErrNotFound
	}
	return nil
}

func (s *Store) GetLatestDeployment(ctx context.Context, appID, envID string) (*types.Deployment, error) {
	var r deployRow
	err := s.db.QueryRowContext(ctx,
		`SELECT id, app_id, app_name, environment_id, environment_name, image, version, status, config, container_id, rollback_from_id, created_at, started_at, completed_at FROM deployments WHERE app_id = ? AND environment_id = ? AND status = ? ORDER BY created_at DESC LIMIT 1`,
		appID, envID, DeploymentActive).Scan(&r.ID, &r.AppID, &r.AppName, &r.EnvironmentID, &r.EnvironmentName, &r.Image, &r.Version, &r.Status, &r.Config, &r.ContainerID, &r.RollbackFromID, &r.CreatedAt, &r.StartedAt, &r.CompletedAt)
	if err == sql.ErrNoRows {
		return nil, types.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get latest deployment: %w", err)
	}
	return scanDeployment(r)
}

func scanDeployment(r deployRow) (*types.Deployment, error) {
	ca, _ := parseTime(r.CreatedAt)
	var started, completed *time.Time
	if r.StartedAt != nil {
		v, err := parseTime(*r.StartedAt)
		if err == nil {
			started = &v
		}
	}
	if r.CompletedAt != nil {
		v, err := parseTime(*r.CompletedAt)
		if err == nil {
			completed = &v
		}
	}
	return &types.Deployment{
		ID:               r.ID,
		AppID:            r.AppID,
		AppName:          r.AppName,
		EnvironmentID:    r.EnvironmentID,
		EnvironmentName:  r.EnvironmentName,
		Image:            r.Image,
		Version:          r.Version,
		Status:           types.DeploymentStatus(r.Status),
		Config:           json.RawMessage(r.Config),
		ContainerID:      r.ContainerID,
		RollbackFromID:   r.RollbackFromID,
		CreatedAt:        ca,
		StartedAt:        started,
		CompletedAt:      completed,
	}, nil
}

func (s *Store) CreateSecret(ctx context.Context, sec *types.Secret, encryptedValue []byte) error {
	sec.ID = newID()
	sec.CreatedAt = time.Now().UTC()
	sec.UpdatedAt = sec.CreatedAt
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO secrets (id, app_id, app_name, environment_id, environment_name, name, encrypted_value, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sec.ID, sec.AppID, sec.AppName, sec.EnvironmentID, sec.EnvironmentName, sec.Name, encryptedValue, sec.CreatedAt.Format(time.RFC3339), sec.UpdatedAt.Format(time.RFC3339))
	if err != nil {
		if isConstraintError(err) {
			return types.ErrAlreadyExists
		}
		return fmt.Errorf("insert secret: %w", err)
	}
	return nil
}

func (s *Store) GetSecret(ctx context.Context, appID, envID, name string) (*types.Secret, []byte, error) {
	var r secretRow
	var encrypted []byte
	err := s.db.QueryRowContext(ctx,
		`SELECT id, app_id, app_name, environment_id, environment_name, name, created_at, updated_at FROM secrets WHERE app_id = ? AND environment_id = ? AND name = ?`,
		appID, envID, name).Scan(&r.ID, &r.AppID, &r.AppName, &r.EnvironmentID, &r.EnvironmentName, &r.Name, &r.CreatedAt, &r.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil, types.ErrNotFound
	}
	if err != nil {
		return nil, nil, fmt.Errorf("get secret: %w", err)
	}
	err = s.db.QueryRowContext(ctx,
		`SELECT encrypted_value FROM secrets WHERE id = ?`, r.ID).Scan(&encrypted)
	if err != nil {
		return nil, nil, fmt.Errorf("get secret value: %w", err)
	}
	ca, _ := parseTime(r.CreatedAt)
	ua, _ := parseTime(r.UpdatedAt)
	return &types.Secret{
		ID: r.ID, AppID: r.AppID, AppName: r.AppName,
		EnvironmentID: r.EnvironmentID, EnvironmentName: r.EnvironmentName,
		Name: r.Name, CreatedAt: ca, UpdatedAt: ua,
	}, encrypted, nil
}

func (s *Store) ListSecrets(ctx context.Context, appID, envID string) ([]*types.Secret, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, app_id, app_name, environment_id, environment_name, name, created_at, updated_at FROM secrets WHERE app_id = ? AND environment_id = ? ORDER BY name`,
		appID, envID)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}
	defer rows.Close()
	var secs []*types.Secret
	for rows.Next() {
		var r secretRow
		if err := rows.Scan(&r.ID, &r.AppID, &r.AppName, &r.EnvironmentID, &r.EnvironmentName, &r.Name, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan secret: %w", err)
		}
		ca, _ := parseTime(r.CreatedAt)
		ua, _ := parseTime(r.UpdatedAt)
		secs = append(secs, &types.Secret{
			ID: r.ID, AppID: r.AppID, AppName: r.AppName,
			EnvironmentID: r.EnvironmentID, EnvironmentName: r.EnvironmentName,
			Name: r.Name, CreatedAt: ca, UpdatedAt: ua,
		})
	}
	return secs, rows.Err()
}

func (s *Store) DeleteSecret(ctx context.Context, appID, envID, name string) error {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM secrets WHERE app_id = ? AND environment_id = ? AND name = ?`,
		appID, envID, name)
	if err != nil {
		return fmt.Errorf("delete secret: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return types.ErrNotFound
	}
	return nil
}

func (s *Store) CreateOperation(ctx context.Context, op *types.Operation) error {
	op.ID = newID()
	op.CreatedAt = time.Now().UTC()
	params := op.Params
	if params == nil {
		params = json.RawMessage("{}")
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO operations (id, type, resource_type, resource_id, status, params, log, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		op.ID, op.Type, op.ResourceType, op.ResourceID, op.Status, string(params), op.Log, op.CreatedAt.Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("insert operation: %w", err)
	}
	return nil
}

func (s *Store) GetOperation(ctx context.Context, id string) (*types.Operation, error) {
	var r opRow
	err := s.db.QueryRowContext(ctx,
		`SELECT id, type, resource_type, resource_id, status, params, log, created_at, completed_at FROM operations WHERE id = ?`, id).
		Scan(&r.ID, &r.Type, &r.ResourceType, &r.ResourceID, &r.Status, &r.Params, &r.Log, &r.CreatedAt, &r.CompletedAt)
	if err == sql.ErrNoRows {
		return nil, types.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get operation: %w", err)
	}
	return scanOperation(r)
}

func (s *Store) ListOperations(ctx context.Context, resourceType, resourceID string) ([]*types.Operation, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, type, resource_type, resource_id, status, params, log, created_at, completed_at FROM operations WHERE resource_type = ? AND resource_id = ? ORDER BY created_at DESC`,
		resourceType, resourceID)
	if err != nil {
		return nil, fmt.Errorf("list operations: %w", err)
	}
	defer rows.Close()
	var ops []*types.Operation
	for rows.Next() {
		var r opRow
		if err := rows.Scan(&r.ID, &r.Type, &r.ResourceType, &r.ResourceID, &r.Status, &r.Params, &r.Log, &r.CreatedAt, &r.CompletedAt); err != nil {
			return nil, fmt.Errorf("scan operation: %w", err)
		}
		op, err := scanOperation(r)
		if err != nil {
			return nil, err
		}
		ops = append(ops, op)
	}
	return ops, rows.Err()
}

func (s *Store) UpdateOperation(ctx context.Context, op *types.Operation) error {
	var completed *string
	if op.CompletedAt != nil {
		v := op.CompletedAt.Format(time.RFC3339)
		completed = &v
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE operations SET status = ?, log = ?, completed_at = ? WHERE id = ?`,
		op.Status, op.Log, completed, op.ID)
	if err != nil {
		return fmt.Errorf("update operation: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return types.ErrNotFound
	}
	return nil
}

func scanOperation(r opRow) (*types.Operation, error) {
	ca, _ := parseTime(r.CreatedAt)
	var completed *time.Time
	if r.CompletedAt != nil {
		v, err := parseTime(*r.CompletedAt)
		if err == nil {
			completed = &v
		}
	}
	return &types.Operation{
		ID: r.ID, Type: types.OperationType(r.Type),
		ResourceType: r.ResourceType, ResourceID: r.ResourceID,
		Status: types.OperationStatus(r.Status),
		Params: json.RawMessage(r.Params), Log: r.Log,
		CreatedAt: ca, CompletedAt: completed,
	}, nil
}

func isConstraintError(err error) bool {
	if err == nil {
		return false
	}
	errStr := err.Error()
	return contains(errStr, "UNIQUE constraint") || contains(errStr, "UNIQUE")
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

const DeploymentActive = "active"
