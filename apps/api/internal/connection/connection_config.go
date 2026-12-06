package connection

import (
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/dendianugerah/velld/internal/settings"
	"github.com/go-sql-driver/mysql"
	"github.com/lib/pq"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const probeTimeout = 15 * time.Second

type ConnectionManager struct {
	openSQL func(context.Context, ConnectionConfig) (*sql.DB, error)
}

func NewConnectionManager() *ConnectionManager {
	return &ConnectionManager{openSQL: openSQLDatabase}
}

type databaseProbe struct {
	db        *sql.DB
	mongo     *mongo.Client
	tunnel    *SSHTunnel
	closeOnce sync.Once
}

func (p *databaseProbe) close() {
	p.closeOnce.Do(func() {
		if p.tunnel != nil {
			_ = p.tunnel.Stop()
		}
		if p.db != nil {
			_ = p.db.Close()
		}
		if p.mongo != nil {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = p.mongo.Disconnect(ctx)
		}
	})
}

func (cm *ConnectionManager) connect(ctx context.Context, config ConnectionConfig) (_ *databaseProbe, err error) {
	if err := validateConnectionDestination(config); err != nil {
		return nil, err
	}
	probe := &databaseProbe{}
	defer func() {
		if err != nil {
			probe.close()
		}
	}()

	targetHost := config.Host
	if config.SSHEnabled {
		probe.tunnel, err = NewSSHTunnel(
			config.SSHHost, config.SSHPort, config.SSHUsername, config.SSHPassword,
			config.SSHPrivateKey, config.Host, config.Port,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to create SSH tunnel: %w", err)
		}
		if err = probe.tunnel.StartContext(ctx); err != nil {
			return nil, fmt.Errorf("failed to start SSH tunnel: %w", err)
		}
		config.Host, config.Port = "127.0.0.1", probe.tunnel.GetLocalPort()
	}

	if config.Type == "mongodb" {
		clientOptions := options.Client().SetHosts([]string{net.JoinHostPort(config.Host, strconv.Itoa(config.Port))})
		if config.SSL {
			clientOptions.SetTLSConfig(&tls.Config{ServerName: targetHost, MinVersion: tls.VersionTLS12})
		}
		if config.SSHEnabled {
			clientOptions.SetDirect(true)
		} else {
			clientOptions.SetDialer(dataDialer{})
		}
		if config.Username != "" {
			authSource := config.MongoAuthSource
			if authSource == "" {
				authSource = config.Database
			}
			if authSource == "" {
				authSource = "admin"
			}
			clientOptions.SetAuth(options.Credential{
				Username: config.Username, Password: config.Password, PasswordSet: true, AuthSource: authSource,
			})
		}
		probe.mongo, err = mongo.Connect(ctx, clientOptions)
		if err != nil {
			return nil, err
		}
		err = probe.mongo.Ping(ctx, nil)
	} else {
		probe.db, err = cm.openSQL(ctx, config)
		if err != nil {
			return nil, err
		}
		err = probe.db.PingContext(ctx)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return probe, nil
}

type dataDialer struct{}

func (dataDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, rawPort, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil {
		return nil, err
	}
	if err := settings.ValidateDataHost(host, port); err != nil {
		return nil, err
	}
	return (&net.Dialer{}).DialContext(ctx, network, addr)
}

type probeDialer struct {
	net.Dialer
	probeContext context.Context
}

func (d probeDialer) Dial(network, addr string) (net.Conn, error) {
	return d.DialContext(d.probeContext, network, addr)
}

func (d probeDialer) DialTimeout(network, addr string, timeout time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(d.probeContext, timeout)
	defer cancel()
	return d.DialContext(ctx, network, addr)
}

func (d probeDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if err := d.probeContext.Err(); err != nil {
		return nil, err
	}
	conn, err := d.Dialer.DialContext(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(d.probeContext, func() { _ = conn.Close() })
	return &probeConn{Conn: conn, stop: stop}, nil
}

type probeConn struct {
	net.Conn
	stop func() bool
}

func (conn *probeConn) Close() error {
	conn.stop()
	return conn.Conn.Close()
}

func openSQLDatabase(ctx context.Context, config ConnectionConfig) (*sql.DB, error) {
	addr := net.JoinHostPort(config.Host, strconv.Itoa(config.Port))
	switch config.Type {
	case "mysql", "mariadb":
		database := config.Database
		if database == "" {
			database = "information_schema"
		}
		dsn := mysql.NewConfig()
		dsn.User, dsn.Passwd = config.Username, config.Password
		dsn.Net, dsn.Addr = "tcp", addr
		dsn.DBName, dsn.TLSConfig = database, strconv.FormatBool(config.SSL)
		connector, err := mysql.NewConnector(dsn)
		if err != nil {
			return nil, err
		}
		return sql.OpenDB(connector), nil
	case "postgresql":
		sslMode := "disable"
		if config.SSL {
			sslMode = "require"
		}
		database := config.Database
		if database == "" {
			database = "postgres"
		}
		dsn := url.URL{
			Scheme: "postgres", Host: addr,
			User: url.UserPassword(config.Username, config.Password), Path: "/" + database,
			RawQuery: url.Values{"sslmode": {sslMode}, "connect_timeout": {"15"}}.Encode(),
		}
		connector, err := pq.NewConnector(dsn.String())
		if err != nil {
			return nil, err
		}
		connector.Dialer(probeDialer{probeContext: ctx})
		return sql.OpenDB(connector), nil
	default:
		return nil, fmt.Errorf("unsupported database type: %s", config.Type)
	}
}

func (p *databaseProbe) databaseSize(ctx context.Context, config ConnectionConfig) (int64, error) {
	var query string
	switch config.Type {
	case "postgresql":
		query = "SELECT pg_database_size(current_database())"
	case "mysql", "mariadb":
		query = `SELECT COALESCE(SUM(data_length + index_length), 0)
			FROM information_schema.tables WHERE table_schema = DATABASE()`
	case "mongodb":
		database := config.Database
		if database == "" {
			database = "admin"
		}
		var stats struct {
			DataSize *float64 `bson:"dataSize"`
		}
		result := p.mongo.Database(database).RunCommand(ctx, bson.D{
			{Key: "dbStats", Value: 1},
			{Key: "scale", Value: 1},
		})
		if err := result.Decode(&stats); err != nil {
			return 0, err
		}
		if stats.DataSize == nil {
			return 0, fmt.Errorf("MongoDB size response is missing dataSize")
		}
		return int64(*stats.DataSize), nil
	}
	var size int64
	err := p.db.QueryRowContext(ctx, query).Scan(&size)
	return size, err
}

func (cm *ConnectionManager) discoverDatabases(ctx context.Context, config ConnectionConfig) ([]string, error) {
	probe, err := cm.connect(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("failed to connect for discovery: %w", err)
	}
	defer probe.close()

	result := []string{}
	var query string
	switch config.Type {
	case "postgresql":
		query = `SELECT datname FROM pg_database WHERE NOT datistemplate AND datname <> 'postgres' ORDER BY datname`
	case "mysql", "mariadb":
		query = `SELECT SCHEMA_NAME FROM information_schema.SCHEMATA
			WHERE SCHEMA_NAME NOT IN ('information_schema', 'mysql', 'performance_schema', 'sys') ORDER BY SCHEMA_NAME`
	case "mongodb":
		names, err := probe.mongo.ListDatabaseNames(ctx, bson.D{})
		if err != nil {
			return nil, fmt.Errorf("failed to list databases: %w", err)
		}
		for _, name := range names {
			if name != "admin" && name != "local" && name != "config" {
				result = append(result, name)
			}
		}
		return result, nil
	}
	rows, err := probe.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query databases: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		result = append(result, name)
	}
	return result, rows.Err()
}
