package dbsource

import (
	"context"
	"database/sql"
	stderrors "errors"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/coffeehc/base/errors"
	"github.com/coffeehc/base/log"
	"github.com/coffeehc/commons/dbsource/dialect"
	"github.com/coffeehc/commons/dbsource/pgdialect"
	"github.com/coffeehc/commons/dbsource/sqlxdialect"
	"github.com/coffeehc/commons/sqlbuilder"
	"github.com/jmoiron/sqlx/reflectx"
	"go.uber.org/zap"
)

// ContextKey_EnableLog enables SQL debug logging for one context when it contains any value.
var ContextKey_EnableLog = "__DB_EnableLog"

// EnableLog enables SQL debug logging process-wide.
var EnableLog = false

// NewService opens the configured database and creates the single driver-neutral service.
func NewService(config *Config) Service {
	service, err := Open(context.Background(), config)
	if err != nil {
		log.Panic("初始化数据库失败", zap.Error(err))
	}
	return service
}

// Open creates one independent database service whose lifecycle is owned by the caller.
func Open(ctx context.Context, config *Config) (Service, error) {
	if config == nil {
		return nil, fmt.Errorf("数据库配置不能为空")
	}
	mapper := config.Mapper
	if mapper == nil {
		mapper = DBMapperFunc
	}
	databaseDialect, err := newDialect(ctx, config, mapper)
	if err != nil {
		return nil, err
	}
	return &serviceImpl{
		databaseType: config.getDBType(),
		dialect:      databaseDialect,
		monitors:     make([]HandleMonitor, 0),
	}, nil
}

func newDialect(ctx context.Context, config *Config, mapper *reflectx.Mapper) (dialect.Dialect, error) {
	lifetime := time.Duration(config.ConnMaxLifetimeSec) * time.Second
	switch config.getDBType() {
	case POSTGRES:
		return pgdialect.New(ctx, &pgdialect.Config{
			DataSourceName:  buildDataSourceNameForPostgresSQL(config),
			MaxOpenConns:    config.MaxOpenConns,
			ConnMaxLifetime: lifetime,
			Mapper:          mapper,
		})
	case MYSQL:
		return sqlxdialect.New(ctx, &sqlxdialect.Config{
			Name:            string(MYSQL),
			DriverName:      string(MYSQL),
			DataSourceName:  buildDataSourceNameForMySQL(config),
			IdentifierQuote: "`",
			MaxOpenConns:    config.MaxOpenConns,
			MaxIdleConns:    config.MaxIdleConns,
			ConnMaxLifetime: lifetime,
			Mapper:          mapper,
		})
	case SQLITE:
		return sqlxdialect.New(ctx, &sqlxdialect.Config{
			Name:            string(SQLITE),
			DriverName:      string(SQLITE),
			DataSourceName:  config.LocalDbPath,
			IdentifierQuote: "`",
			MaxOpenConns:    config.MaxOpenConns,
			MaxIdleConns:    config.MaxIdleConns,
			ConnMaxLifetime: lifetime,
			Mapper:          mapper,
		})
	default:
		return nil, fmt.Errorf("不支持的数据库类型 %q", config.DbType)
	}
}

type serviceImpl struct {
	databaseType  DbType
	dialect       dialect.Dialect
	monitors      []HandleMonitor
	monitorsMutex sync.RWMutex
}

var _ Service = (*serviceImpl)(nil)
var _ Connection = (*connectionImpl)(nil)
var _ Statement = (*statementImpl)(nil)
var _ Transaction = (*transactionImpl)(nil)

func (impl *serviceImpl) RegisterHandleMonitor(monitor HandleMonitor) {
	if monitor == nil {
		return
	}
	impl.monitorsMutex.Lock()
	defer impl.monitorsMutex.Unlock()
	for _, current := range impl.monitors {
		if current.Name() == monitor.Name() {
			log.Warn("监视器重复", zap.String("name", monitor.Name()))
			return
		}
	}
	impl.monitors = append(impl.monitors, monitor)
}

func (impl *serviceImpl) addMonitorRecord(query string, delay time.Duration, handleType HandleType) {
	impl.monitorsMutex.RLock()
	monitors := append([]HandleMonitor(nil), impl.monitors...)
	impl.monitorsMutex.RUnlock()
	for _, monitor := range monitors {
		monitor.AddRecord(query, delay, handleType)
	}
}

func (impl *serviceImpl) DeleteById(ctx context.Context, tableName string, id int64) error {
	_, err := impl.ExecContext(ctx, fmt.Sprintf("delete from %s where %s=?", impl.QuoteIdentifier(tableName), impl.QuoteIdentifier("id")), id)
	return err
}

func (impl *serviceImpl) InsertContext(ctx context.Context, query string, args ...any) (int64, int64, error) {
	rewrittenQuery := impl.dialect.Rewrite(query)
	impl.logSQL(ctx, "dbInsert", rewrittenQuery, args)
	startedAt := time.Now()
	result, err := impl.dialect.Exec(ctx, query, args...)
	impl.addMonitorRecord(rewrittenQuery, time.Since(startedAt), HandleTypeExec)
	if err != nil {
		if !isContextCancellation(ctx, err) {
			log.DPanic("执行插入失败", zap.String("sql", rewrittenQuery), zap.Error(err))
		}
		return 0, 0, convertOperationError(ctx, err)
	}
	return result.LastInsertID, result.RowsAffected, nil
}

func (impl *serviceImpl) ExecContext(ctx context.Context, query string, args ...any) (int64, error) {
	return impl.execContextWith(ctx, impl.dialect, query, args...)
}

func (impl *serviceImpl) execContextWith(ctx context.Context, executor dialect.Executor, query string, args ...any) (int64, error) {
	rewrittenQuery := impl.dialect.Rewrite(query)
	impl.logSQL(ctx, "dbExec", rewrittenQuery, args)
	startedAt := time.Now()
	result, err := executor.Exec(ctx, query, args...)
	impl.addMonitorRecord(rewrittenQuery, time.Since(startedAt), HandleTypeExec)
	if err != nil {
		if !isContextCancellation(ctx, err) {
			log.DPanic("执行 SQL 失败", zap.String("sql", rewrittenQuery), zap.Error(err))
		}
		return 0, convertOperationError(ctx, err)
	}
	return result.RowsAffected, nil
}

func (impl *serviceImpl) QueryContext(ctx context.Context, dest any, query string, args ...any) error {
	return impl.queryContextWith(ctx, impl.dialect, dest, query, args...)
}

func (impl *serviceImpl) queryContextWith(ctx context.Context, executor dialect.Executor, dest any, query string, args ...any) error {
	if err := validateDestination(dest); err != nil {
		return err
	}
	rewrittenQuery := impl.dialect.Rewrite(query)
	impl.logSQL(ctx, "dbQuery", rewrittenQuery, args)
	startedAt := time.Now()
	err := executor.Select(ctx, dest, query, args...)
	impl.addMonitorRecord(rewrittenQuery, time.Since(startedAt), HandleTypeQuery)
	if err != nil {
		if !isContextCancellation(ctx, err) {
			log.DPanic("执行查询失败", zap.String("sql", rewrittenQuery), zap.Error(err))
		}
		return convertOperationError(ctx, err)
	}
	return nil
}

func (impl *serviceImpl) QueryRowContext(ctx context.Context, dest any, query string, args ...any) (bool, error) {
	return impl.queryRowContextWith(ctx, impl.dialect, dest, query, args...)
}

func (impl *serviceImpl) queryRowContextWith(ctx context.Context, executor dialect.Executor, dest any, query string, args ...any) (bool, error) {
	if err := validateDestination(dest); err != nil {
		return false, err
	}
	rewrittenQuery := impl.dialect.Rewrite(query)
	impl.logSQL(ctx, "dbQueryRow", rewrittenQuery, args)
	startedAt := time.Now()
	found, err := executor.Get(ctx, dest, query, args...)
	impl.addMonitorRecord(rewrittenQuery, time.Since(startedAt), HandleTypeQueryRow)
	if err != nil {
		if !isContextCancellation(ctx, err) {
			log.DPanic("执行单行查询失败", zap.String("sql", rewrittenQuery), zap.Error(err))
		}
		return false, convertOperationError(ctx, err)
	}
	return found, nil
}

func (impl *serviceImpl) QueryRowsContext(ctx context.Context, query string, args ...any) (Rows, error) {
	return impl.queryRowsContextWith(ctx, impl.dialect, query, args...)
}

func (impl *serviceImpl) queryRowsContextWith(ctx context.Context, executor dialect.Executor, query string, args ...any) (Rows, error) {
	rewrittenQuery := impl.dialect.Rewrite(query)
	impl.logSQL(ctx, "dbQueryRows", rewrittenQuery, args)
	startedAt := time.Now()
	rows, err := executor.Query(ctx, query, args...)
	impl.addMonitorRecord(rewrittenQuery, time.Since(startedAt), HandleTypeQuery)
	if err != nil {
		if !isContextCancellation(ctx, err) {
			log.DPanic("打开查询结果失败", zap.String("sql", rewrittenQuery), zap.Error(err))
		}
		return nil, convertOperationError(ctx, err)
	}
	return rows, nil
}

func (impl *serviceImpl) PrepareContext(ctx context.Context, query string) (Statement, error) {
	return impl.prepareContextWith(ctx, impl.dialect, query)
}

func (impl *serviceImpl) prepareContextWith(ctx context.Context, executor dialect.Executor, query string) (Statement, error) {
	rewrittenQuery := impl.dialect.Rewrite(query)
	statement, err := executor.Prepare(ctx, query)
	if err != nil {
		if !isContextCancellation(ctx, err) {
			log.DPanic("准备 SQL 失败", zap.String("sql", rewrittenQuery), zap.Error(err))
		}
		return nil, convertOperationError(ctx, err)
	}
	return &statementImpl{service: impl, statement: statement, query: rewrittenQuery}, nil
}

func (impl *serviceImpl) BeginTx(ctx context.Context, options *sql.TxOptions) (Transaction, error) {
	transaction, err := impl.dialect.BeginTx(ctx, options)
	if err != nil {
		return nil, convertOperationError(ctx, err)
	}
	return &transactionImpl{
		executorImpl: executorImpl{service: impl, executor: transaction},
		transaction:  transaction,
	}, nil
}

func (impl *serviceImpl) AcquireConnection(ctx context.Context) (Connection, error) {
	connection, err := impl.dialect.Acquire(ctx)
	if err != nil {
		return nil, convertOperationError(ctx, err)
	}
	return &connectionImpl{
		executorImpl: executorImpl{service: impl, executor: connection},
		connection:   connection,
	}, nil
}

func (impl *serviceImpl) HandleTx(ctx context.Context, handle func(context.Context) error) error {
	return impl.HandleTxWithOptions(ctx, nil, handle)
}

func (impl *serviceImpl) HandleTxWithOptions(ctx context.Context, options *sql.TxOptions, handle func(context.Context) error) error {
	err := impl.dialect.HandleTx(ctx, options, handle)
	if err != nil && !isContextCancellation(ctx, err) {
		log.Error("数据库事务执行失败", zap.Error(err))
	}
	return err
}

func (impl *serviceImpl) Update(ctx context.Context, tableName string, limitFields map[string]bool, update *sqlbuilder.Update) (*sqlbuilder.UpdateResult, error) {
	sqlContext, err := sqlbuilder.BuildUpdate(tableName, update.GetId(), limitFields, update.GetFields(), update.GetConditions())
	if err != nil {
		return nil, err
	}
	if sqlContext == nil {
		return nil, nil
	}
	count, err := impl.ExecContext(ctx, sqlContext.Sql, sqlContext.Params...)
	if err != nil {
		return nil, err
	}
	return &sqlbuilder.UpdateResult{Count: count}, nil
}

func (impl *serviceImpl) Query(ctx context.Context, dest any, colNames, tableName string, maxPageSize int64, query *sqlbuilder.Query, options *sqlbuilder.QueryOptions) (int64, error) {
	pageSQL, totalSQL, err := sqlbuilder.BuildQuery(colNames, tableName, maxPageSize, query, options)
	if err != nil {
		return 0, err
	}
	if err := impl.QueryContext(ctx, dest, pageSQL.Sql, pageSQL.Params...); err != nil {
		return 0, err
	}
	if totalSQL == nil {
		return 0, nil
	}
	var total int64
	found, err := impl.QueryRowContext(ctx, &total, totalSQL.Sql, totalSQL.Params...)
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, sql.ErrNoRows
	}
	return total, nil
}

func (impl *serviceImpl) DatabaseType() DbType {
	return impl.databaseType
}

func (impl *serviceImpl) QuoteIdentifier(identifier string) string {
	return impl.dialect.QuoteIdentifier(identifier)
}

func (impl *serviceImpl) Ping(ctx context.Context) error {
	return impl.dialect.Ping(ctx)
}

func (impl *serviceImpl) Stats() dialect.PoolStats {
	return impl.dialect.Stats()
}

func (impl *serviceImpl) Close(ctx context.Context) error {
	return impl.dialect.Close(ctx)
}

func (impl *serviceImpl) logSQL(ctx context.Context, action, query string, args []any) {
	if EnableLog || ctx.Value(ContextKey_EnableLog) != nil {
		log.Debug(action, zap.String("sql", query), zap.Any("params", args))
	}
}

func validateDestination(dest any) error {
	if dest == nil {
		return errors.SystemError("查询目标必须是非空指针")
	}
	value := reflect.ValueOf(dest)
	if value.Kind() != reflect.Ptr || value.IsNil() {
		return errors.SystemError("查询目标必须是非空指针")
	}
	return nil
}

type executorImpl struct {
	service  *serviceImpl
	executor dialect.Executor
}

func (impl *executorImpl) ExecContext(ctx context.Context, query string, args ...any) (int64, error) {
	return impl.service.execContextWith(ctx, impl.executor, query, args...)
}

func (impl *executorImpl) QueryContext(ctx context.Context, dest any, query string, args ...any) error {
	return impl.service.queryContextWith(ctx, impl.executor, dest, query, args...)
}

func (impl *executorImpl) QueryRowContext(ctx context.Context, dest any, query string, args ...any) (bool, error) {
	return impl.service.queryRowContextWith(ctx, impl.executor, dest, query, args...)
}

func (impl *executorImpl) QueryRowsContext(ctx context.Context, query string, args ...any) (Rows, error) {
	return impl.service.queryRowsContextWith(ctx, impl.executor, query, args...)
}

func (impl *executorImpl) PrepareContext(ctx context.Context, query string) (Statement, error) {
	return impl.service.prepareContextWith(ctx, impl.executor, query)
}

type transactionImpl struct {
	executorImpl
	transaction dialect.Transaction
}

func (impl *transactionImpl) Commit(ctx context.Context) error {
	if err := impl.transaction.Commit(ctx); err != nil {
		return convertOperationError(ctx, err)
	}
	return nil
}

func (impl *transactionImpl) Rollback(ctx context.Context) error {
	if err := impl.transaction.Rollback(ctx); err != nil {
		return convertOperationError(ctx, err)
	}
	return nil
}

type connectionImpl struct {
	executorImpl
	connection dialect.Connection
}

func (impl *connectionImpl) BeginTx(ctx context.Context, options *sql.TxOptions) (Transaction, error) {
	transaction, err := impl.connection.BeginTx(ctx, options)
	if err != nil {
		return nil, convertOperationError(ctx, err)
	}
	return &transactionImpl{
		executorImpl: executorImpl{service: impl.service, executor: transaction},
		transaction:  transaction,
	}, nil
}

func (impl *connectionImpl) Ping(ctx context.Context) error {
	if err := impl.connection.Ping(ctx); err != nil {
		return convertOperationError(ctx, err)
	}
	return nil
}

func (impl *connectionImpl) Close(ctx context.Context) error {
	if err := impl.connection.Close(ctx); err != nil {
		return convertOperationError(ctx, err)
	}
	return nil
}

type statementImpl struct {
	service   *serviceImpl
	statement dialect.Statement
	query     string
}

func (impl *statementImpl) Exec(ctx context.Context, args ...any) (dialect.Result, error) {
	impl.service.logSQL(ctx, "dbStatementExec", impl.query, args)
	startedAt := time.Now()
	result, err := impl.statement.Exec(ctx, args...)
	impl.service.addMonitorRecord(impl.query, time.Since(startedAt), HandleTypeExec)
	if err != nil {
		if !isContextCancellation(ctx, err) {
			log.DPanic("执行预处理 SQL 失败", zap.String("sql", impl.query), zap.Error(err))
		}
		return dialect.Result{}, convertOperationError(ctx, err)
	}
	return result, nil
}

func (impl *statementImpl) Close(ctx context.Context) error {
	return impl.statement.Close(ctx)
}

// Start verifies that the database remains reachable when the plugin starts.
func (impl *serviceImpl) Start(ctx context.Context) error {
	return impl.Ping(ctx)
}

// Stop closes the active dialect connection pool.
func (impl *serviceImpl) Stop(ctx context.Context) error {
	return impl.Close(ctx)
}

// isContextCancellation requires the operation error to identify the caller's completed
// context. A server timeout or an unrelated error racing with cancellation is not enough.
// Every joined cause must qualify, so rollback failures cannot be hidden by cancellation.
func isContextCancellation(ctx context.Context, err error) bool {
	contextErr := ctx.Err()
	if contextErr == nil || !stderrors.Is(err, contextErr) {
		return false
	}
	switch wrapped := err.(type) {
	case interface{ Unwrap() []error }:
		for _, cause := range wrapped.Unwrap() {
			if !isContextCancellation(ctx, cause) {
				return false
			}
		}
	case interface{ Unwrap() error }:
		return isContextCancellation(ctx, wrapped.Unwrap())
	}
	return true
}

// convertOperationError preserves standard cancellation identity locally because
// base/errors.ConverError does not expose Unwrap. Real errors keep its existing contract.
func convertOperationError(ctx context.Context, err error) error {
	if isContextCancellation(ctx, err) {
		return fmt.Errorf("数据库操作取消: %w", err)
	}
	return errors.ConverError(err)
}
