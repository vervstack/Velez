package jobs

import (
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/stretchr/testify/require"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/patterns/db_patterns/pg_pattern"
	"go.vervstack.ru/Velez/internal/service/secrets"
	"go.vervstack.ru/Velez/internal/service/user_errors"
	"go.vervstack.ru/Velez/internal/storage/environments"
	"go.vervstack.ru/Velez/tests/test_helper"
)

const (
	testPgUser     = "admin"
	testPgPassword = "s3cret"
	testPgDbName   = "appdb"

	testPgEnvUser     = "envuser"
	testPgEnvPassword = "envpwd"
)

func Test_ResolvePgLogin_EnvWinsRequestFillsGaps(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		env       map[string]string
		superuser string
		password  string
		want      pgLogin
	}{
		{
			name: "env carries everything",
			env: map[string]string{
				pg_pattern.UserEnvVariable:     testPgEnvUser,
				pg_pattern.PasswordEnvVariable: testPgEnvPassword,
				pg_pattern.DbEnvVariable:       testPgDbName,
			},
			superuser: testPgUser,
			password:  testPgPassword,
			want:      pgLogin{superuser: testPgEnvUser, password: testPgEnvPassword, dbName: testPgDbName},
		},
		{
			name:      "request supplies both, db defaults",
			env:       map[string]string{},
			superuser: testPgUser,
			password:  testPgPassword,
			want:      pgLogin{superuser: testPgUser, password: testPgPassword, dbName: registeredPgDefaultDbName},
		},
		{
			name:      "request fills only the missing password",
			env:       map[string]string{pg_pattern.UserEnvVariable: testPgEnvUser},
			superuser: testPgUser,
			password:  testPgPassword,
			want:      pgLogin{superuser: testPgEnvUser, password: testPgPassword, dbName: registeredPgDefaultDbName},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := resolvePgLogin(tc.env, tc.superuser, tc.password, "")
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func Test_ResolvePgLogin_MissingCredentialsAreRefused(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		env       map[string]string
		superuser string
		password  string
	}{
		{"nothing anywhere", map[string]string{}, "", ""},
		{"password missing", map[string]string{pg_pattern.UserEnvVariable: testPgUser}, "", ""},
		{"user missing", map[string]string{pg_pattern.PasswordEnvVariable: testPgPassword}, "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := resolvePgLogin(tc.env, tc.superuser, tc.password, "")
			require.ErrorIs(t, err, user_errors.ErrPgCredentialsRequired)
		})
	}
}

func Test_PgMissingEnv_StampsOnlyMissingKeys(t *testing.T) {
	t.Parallel()

	login := pgLogin{superuser: testPgUser, password: testPgPassword, dbName: registeredPgDefaultDbName}

	require.Equal(t, map[string]string{
		pg_pattern.UserEnvVariable:     testPgUser,
		pg_pattern.PasswordEnvVariable: testPgPassword,
	}, pgMissingEnv(map[string]string{}, login))

	require.Equal(t, map[string]string{
		pg_pattern.PasswordEnvVariable: testPgPassword,
	}, pgMissingEnv(map[string]string{pg_pattern.UserEnvVariable: testPgEnvUser}, login))

	require.Empty(t, pgMissingEnv(map[string]string{
		pg_pattern.UserEnvVariable: testPgEnvUser, pg_pattern.PasswordEnvVariable: testPgEnvPassword,
	}, login))
}

func Test_RegisteredLabels_PgPatternStampsPgaasLabel(t *testing.T) {
	t.Parallel()

	pgLabels := registeredLabels(testRegisterServiceName, velez_api.ServicePattern_SERVICE_PATTERN_POSTGRES)

	require.Equal(t, map[string]string{
		labels.VervServiceLabel:   testRegisterServiceName,
		labels.DisplayNameLabel:   testRegisterServiceName,
		labels.PgaasInstanceLabel: labelTrueValue,
	}, pgLabels)

	genericLabels := registeredLabels(testRegisterServiceName, velez_api.ServicePattern_SERVICE_PATTERN_UNSPECIFIED)

	require.Equal(t, registeredServiceLabels(testRegisterServiceName), genericLabels)
}

func Test_VerifyPgLoginJob_UnpublishedUnlabeledContainer(t *testing.T) {
	t.Parallel()

	cli := test_helper.NewRealDockerAPI(t)
	_, runtimes, _ := newRealUpgradeFixture(t, environments.DefaultEnvironmentName)

	const image = "postgres:17-alpine"

	test_helper.EnsurePulled(t, cli, image)

	name := test_helper.UniqueName(t, "pg_unpublished_onboard")
	cfg := &container.Config{
		Image: image,
		Env: []string{
			"POSTGRES_USER=" + testPgUser,
			"POSTGRES_PASSWORD=" + testPgPassword,
			"POSTGRES_DB=" + testPgDbName,
		},
	}

	hostCfg := &container.HostConfig{}
	created, err := cli.ContainerCreate(t.Context(), cfg, hostCfg, nil, nil, name)
	require.NoError(t, err)
	t.Cleanup(func() { test_helper.RemoveContainer(t, cli, created.ID) })

	err = cli.ContainerStart(t.Context(), created.ID, container.StartOptions{})
	require.NoError(t, err)

	runtime, err := runtimes.Runtime(t.Context(), environments.DefaultEnvironmentName)
	require.NoError(t, err)

	info, found, err := runtime.InspectAny(t.Context(), created.ID)
	require.NoError(t, err)
	require.True(t, found)

	_, err = runtime.ContainerAddress(info, pgDefaultPort)
	require.ErrorIs(t, err, user_errors.ErrContainerPortNotPublished)

	payload := &velez_api.RegisterContainerTaskPayload{
		ContainerId: created.ID,
		ServiceName: name,
	}
	job := &verifyPgLoginJob{
		runtimes: runtimes,
		secrets:  secrets.New(newSyncNetworksTestStorage(t)),
		req:      payload,
		pg:       payload,
		ctx:      payload,
	}

	require.Eventually(t, func() bool {
		return job.Do(t.Context()) == nil
	}, 60*time.Second, time.Second)
	require.Equal(t, testPgUser, payload.GetPgSuperuser())

	badLogin := pgLogin{
		superuser: testPgUser,
		password:  "wrong-password",
		dbName:    testPgDbName,
	}

	err = verifyPgLoginExec(t.Context(), runtime, info, badLogin)
	require.ErrorIs(t, err, user_errors.ErrPgLoginFailed)
}

func Test_ResolvePgLogin_PasswordPrecedenceEnvThenPendingThenStored(t *testing.T) {
	t.Parallel()

	envWithPassword := map[string]string{pg_pattern.PasswordEnvVariable: testPgEnvPassword}

	got, err := resolvePgLogin(envWithPassword, testPgUser, "pending", "stored")
	require.NoError(t, err)
	require.Equal(t, testPgEnvPassword, got.password)

	got, err = resolvePgLogin(map[string]string{}, testPgUser, "pending", "stored")
	require.NoError(t, err)
	require.Equal(t, "pending", got.password)

	got, err = resolvePgLogin(map[string]string{}, testPgUser, "", "stored")
	require.NoError(t, err)
	require.Equal(t, "stored", got.password)

	_, err = resolvePgLogin(map[string]string{}, testPgUser, "", "")
	require.ErrorIs(t, err, user_errors.ErrPgCredentialsRequired)
}

func Test_RegisteredPgPendingSecretRef_IsScopedApartFromFinalRef(t *testing.T) {
	t.Parallel()

	pending := RegisteredPgPendingSecretRef("svc/task-1")
	final := registeredPgSecretRef("svc")

	require.Equal(t, "pgaas-pending", pending.Scope)
	require.Equal(t, "svc/task-1", pending.Owner)
	require.Equal(t, "pgaas", final.Scope)
	require.NotEqual(t, pending, final)
}
