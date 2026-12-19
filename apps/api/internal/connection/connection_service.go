package connection

import (
	"context"
	"fmt"
	"strings"

	"github.com/dendianugerah/velld/internal/d1"
	"github.com/dendianugerah/velld/internal/sqlite"
	"github.com/google/uuid"
)

type ConnectionService struct {
	repo    *ConnectionRepository
	manager *ConnectionManager
}

func NewConnectionService(repo *ConnectionRepository, manager *ConnectionManager) *ConnectionService {
	return &ConnectionService{
		repo:    repo,
		manager: manager,
	}
}

func (s *ConnectionService) TestConnection(config ConnectionConfig) (bool, error) {
	return s.testConnection(context.Background(), config)
}

func (s *ConnectionService) testConnection(ctx context.Context, config ConnectionConfig) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	normalizeConnection(&config)
	if config.Type == "d1" || config.Type == "sqlite" {
		_, err := s.checkConnection(ctx, config)
		return err == nil, err
	}
	probe, err := s.manager.connect(ctx, config)
	if err != nil {
		return false, err
	}
	defer probe.close()
	return true, nil
}

func (s *ConnectionService) checkConnection(ctx context.Context, config ConnectionConfig) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	if config.Type == "d1" {
		return d1.NewClient().DatabaseSize(ctx, d1.Credentials{
			AccountID: config.D1AccountID, DatabaseID: config.D1DatabaseID, APIToken: config.D1APIToken,
		})
	}
	if config.Type == "sqlite" {
		return sqlite.ValidateFile(ctx, config.Database)
	}
	probe, err := s.manager.connect(ctx, config)
	if err != nil {
		return 0, err
	}
	defer probe.close()
	size, err := probe.databaseSize(ctx, config)
	if err != nil {
		return 0, fmt.Errorf("connected, but could not determine database size: %w", err)
	}
	return size, nil
}

func normalizeConnection(config *ConnectionConfig) {
	if config.Type == "sqlite" {
		path := strings.TrimSpace(config.Database)
		if path == "" {
			path = strings.TrimSpace(config.Host)
		}
		if normalized, err := sqlite.NormalizePath(path); err == nil {
			path = normalized
		}
		config.Database, config.Host, config.Port, config.SSL = path, path, 0, false
		config.Username, config.Password, config.MongoAuthSource = "", "", ""
		config.D1AccountID, config.D1DatabaseID, config.D1APIToken = "", "", ""
		config.SSHEnabled, config.SSHPort = false, 0
		config.SSHHost, config.SSHUsername, config.SSHPassword, config.SSHPrivateKey = "", "", "", ""
		return
	}
	if config.Type != "d1" {
		config.D1AccountID, config.D1DatabaseID, config.D1APIToken = "", "", ""
		return
	}
	config.D1AccountID = strings.TrimSpace(config.D1AccountID)
	config.D1DatabaseID = strings.TrimSpace(config.D1DatabaseID)
	config.D1APIToken = strings.TrimSpace(config.D1APIToken)
	config.Host, config.Port, config.SSL = d1.Endpoint, 443, true
	config.Database = config.D1DatabaseID
	config.Username, config.Password, config.MongoAuthSource = "", "", ""
	config.SSHEnabled, config.SSHPort = false, 0
	config.SSHHost, config.SSHUsername, config.SSHPassword, config.SSHPrivateKey = "", "", "", ""
}

func (s *ConnectionService) SaveConnection(config ConnectionConfig, userID uuid.UUID) (*StoredConnection, error) {
	return s.saveConnection(context.Background(), config, userID)
}

func (s *ConnectionService) saveConnection(ctx context.Context, config ConnectionConfig, userID uuid.UUID) (*StoredConnection, error) {
	config.ID = uuid.New().String()
	normalizeConnection(&config)
	dbSize, err := s.checkConnection(ctx, config)
	if err != nil {
		return nil, err
	}

	storedConn := StoredConnection{
		ID:              config.ID,
		Name:            config.Name,
		Type:            config.Type,
		Host:            config.Host,
		Port:            config.Port,
		Username:        config.Username,
		Password:        config.Password,
		DatabaseName:    config.Database,
		MongoAuthSource: config.MongoAuthSource,
		D1AccountID:     config.D1AccountID,
		D1DatabaseID:    config.D1DatabaseID,
		D1APIToken:      config.D1APIToken,
		SSL:             config.SSL,
		SSHEnabled:      config.SSHEnabled,
		SSHHost:         config.SSHHost,
		SSHPort:         config.SSHPort,
		SSHUsername:     config.SSHUsername,
		SSHPassword:     config.SSHPassword,
		SSHPrivateKey:   config.SSHPrivateKey,
		UserID:          userID,
		Status:          "connected",
		DatabaseSize:    dbSize,
	}

	if err := s.repo.Save(storedConn); err != nil {
		return nil, err
	}

	return &storedConn, nil
}

func (s *ConnectionService) ListConnections(userID uuid.UUID) ([]ConnectionListItem, error) {
	return s.repo.ListByUserID(userID)
}

func (s *ConnectionService) UpdateConnection(ctx context.Context, config ConnectionConfig, existingConn *StoredConnection) (*StoredConnection, error) {
	if existingConn.Type == "d1" || config.Type == "d1" {
		if existingConn.Type != config.Type {
			return nil, fmt.Errorf("cannot change the engine of a D1 connection")
		}
		if strings.TrimSpace(config.D1APIToken) == "" {
			config.D1APIToken = existingConn.D1APIToken
		}
	}
	if existingConn.Type == "sqlite" || config.Type == "sqlite" {
		if existingConn.Type != config.Type {
			return nil, fmt.Errorf("cannot change the engine of a SQLite connection")
		}
	}
	normalizeConnection(&config)
	dbSize, err := s.checkConnection(ctx, config)
	if err != nil {
		return nil, err
	}

	storedConn := StoredConnection{
		ID:                   config.ID,
		Name:                 config.Name,
		Type:                 config.Type,
		Host:                 config.Host,
		Port:                 config.Port,
		Username:             config.Username,
		Password:             config.Password,
		DatabaseName:         config.Database,
		MongoAuthSource:      config.MongoAuthSource,
		D1AccountID:          config.D1AccountID,
		D1DatabaseID:         config.D1DatabaseID,
		D1APIToken:           config.D1APIToken,
		SSL:                  config.SSL,
		SSHEnabled:           config.SSHEnabled,
		SSHHost:              config.SSHHost,
		SSHPort:              config.SSHPort,
		SSHUsername:          config.SSHUsername,
		SSHPassword:          config.SSHPassword,
		SSHPrivateKey:        config.SSHPrivateKey,
		UserID:               existingConn.UserID,
		Status:               "connected",
		DatabaseSize:         dbSize,
		S3CleanupOnRetention: existingConn.S3CleanupOnRetention, // preserve existing value
	}

	// Update S3 cleanup setting if provided
	if config.S3CleanupOnRetention != nil {
		storedConn.S3CleanupOnRetention = *config.S3CleanupOnRetention
	}

	if err := s.repo.Update(storedConn); err != nil {
		return nil, err
	}

	return &storedConn, nil
}

func (s *ConnectionService) DeleteConnection(id string) error {
	return s.repo.Delete(id)
}

func (s *ConnectionService) DiscoverDatabases(ctx context.Context, conn *StoredConnection) ([]string, error) {
	if conn.Type == "d1" || conn.Type == "sqlite" {
		return []string{}, nil
	}
	config := ConnectionConfig{
		ID:              conn.ID,
		Type:            conn.Type,
		Host:            conn.Host,
		Port:            conn.Port,
		Username:        conn.Username,
		Password:        conn.Password,
		Database:        conn.DatabaseName,
		MongoAuthSource: conn.MongoAuthSource,
		SSL:             conn.SSL,
		SSHEnabled:      conn.SSHEnabled,
		SSHHost:         conn.SSHHost,
		SSHPort:         conn.SSHPort,
		SSHUsername:     conn.SSHUsername,
		SSHPassword:     conn.SSHPassword,
		SSHPrivateKey:   conn.SSHPrivateKey,
	}

	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	return s.manager.discoverDatabases(ctx, config)
}

func (s *ConnectionService) UpdateSelectedDatabases(conn *StoredConnection, databases []string) error {
	if err := validateSelectedDatabases(conn.Type, databases); err != nil {
		return err
	}
	return s.repo.UpdateSelectedDatabases(conn, databases)
}
