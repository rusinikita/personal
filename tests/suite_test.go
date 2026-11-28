package tests

import (
	"context"
	"fmt"
	"hash/fnv"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"personal/gateways"
	"personal/gateways/db"
	"personal/gateways/filestorage"
)

const (
	testS3User   = "rustfs-user"
	testS3Secret = "rustfs-password"
	testS3Region = "us-east-1"
	testS3Bucket = "test-files"
)

type IntegrationTestSuite struct {
	suite.Suite
	pgContainer *postgres.PostgresContainer
	s3Container testcontainers.Container
	conn        *pgx.Conn
	fileStorage gateways.FileStorage

	repo         gateways.DB
	dbMaintainer gateways.DBMaintainer
}

func (s *IntegrationTestSuite) UserID(skip ...int) int64 {
	skipI := 2
	if len(skip) > 0 {
		skipI = skip[0]
	}

	name := testName(skipI)

	return hashTestName(name)
}

func (s *IntegrationTestSuite) Context() context.Context {
	ctx := context.Background()
	ctx = gateways.WithUserID(ctx, s.UserID(3))
	ctx = gateways.WithDB(ctx, s.repo)

	return ctx
}

func (s *IntegrationTestSuite) AfterTest(_, testName string) {
	id := hashTestName(testName)

	s.Require().NoError(s.dbMaintainer.TruncateUserData(context.Background(), id))
}

func (s *IntegrationTestSuite) SetupSuite() {
	homeDir, err := os.UserHomeDir()
	s.Require().NoError(err)

	s.Require().NoError(os.Setenv("DOCKER_HOST", fmt.Sprintf("unix://%s/.colima/default/docker.sock", homeDir)))
	s.Require().NoError(os.Setenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE", "/var/run/docker.sock"))

	ctx := s.Context()

	s.pgContainer, err = postgres.Run(
		ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("test-db"),
		postgres.WithUsername("user"),
		postgres.WithPassword("password"),
		postgres.BasicWaitStrategies(),
	)
	s.Require().NoError(err)

	dbURL, err := s.pgContainer.ConnectionString(ctx, "sslmode=disable")
	s.Require().NoError(err)

	s.conn, err = pgx.Connect(ctx, dbURL)
	s.Require().NoError(err)

	s.Require().NoError(s.conn.Ping(ctx))

	s.repo, s.dbMaintainer = db.NewRepository(s.conn)

	// Apply migrations
	err = s.dbMaintainer.ApplyMigrations(ctx)
	s.Require().NoError(err)

	s.setupFileStorage(ctx)
}

func (s *IntegrationTestSuite) setupFileStorage(ctx context.Context) {
	var err error
	// RustFS is an S3-compatible server; MinIO images are no longer published.
	s.s3Container, err = testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "rustfs/rustfs:1.0.7",
			ExposedPorts: []string{"9000/tcp"},
			Env: map[string]string{
				"RUSTFS_ACCESS_KEY": testS3User,
				"RUSTFS_SECRET_KEY": testS3Secret,
			},
			WaitingFor: wait.ForListeningPort("9000/tcp"),
		},
		Started: true,
	})
	s.Require().NoError(err)

	host, err := s.s3Container.PortEndpoint(ctx, "9000/tcp", "")
	s.Require().NoError(err)

	admin, err := minio.New(host, &minio.Options{
		Creds:  credentials.NewStaticV4(testS3User, testS3Secret, ""),
		Region: testS3Region,
	})
	s.Require().NoError(err)
	s.Require().Eventually(func() bool {
		return admin.MakeBucket(ctx, testS3Bucket, minio.MakeBucketOptions{Region: testS3Region}) == nil
	}, 30*time.Second, 200*time.Millisecond, "create test bucket")

	s.fileStorage, err = filestorage.NewClient("http://"+host, testS3User, testS3Secret, testS3Region, testS3Bucket)
	s.Require().NoError(err)
}

func (s *IntegrationTestSuite) FileStorage() gateways.FileStorage {
	return s.fileStorage
}

func (s *IntegrationTestSuite) TearDownSuite() {
	ctx := s.Context()
	err := s.pgContainer.Terminate(ctx)
	s.Require().NoError(err)

	s.Require().NoError(s.s3Container.Terminate(ctx))

	err = s.conn.Close(ctx)
	s.Require().NoError(err)
}

func TestIntegrationTestSuite(t *testing.T) {
	suite.Run(t, new(IntegrationTestSuite))
}

func (s *IntegrationTestSuite) DB() *pgx.Conn {
	return s.conn
}

func (s *IntegrationTestSuite) Repo() gateways.DB {
	return s.repo
}

func testName(skip int) string {
	pc, _, _, _ := runtime.Caller(skip)
	funcStr := runtime.FuncForPC(pc).Name()

	name := strings.TrimPrefix(funcStr, "personal/tests.(*IntegrationTestSuite).")

	return name
}

func hashTestName(name string) int64 {
	h := fnv.New64a()
	h.Write([]byte(name))
	return int64(h.Sum64())
}
