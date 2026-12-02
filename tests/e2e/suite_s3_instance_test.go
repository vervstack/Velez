//go:build e2e_full

package e2e

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/registry"
	"github.com/docker/docker/client"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/clients/matreshka/pkg/matreshka_api"
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/domain"
	"go.vervstack.ru/Velez/internal/domain/labels"
	"go.vervstack.ru/Velez/internal/jobs"
)

const (
	s3WebUiBinding = "3909/tcp"

	s3LifecycleInstanceName  = "e2e-s3-lifecycle"
	s3ValidationInstanceName = "e2e-s3-validation"
	s3RegistryInstanceName   = "e2e-s3-registry-host"
	s3RegistryServiceName    = "e2e-s3-registry"

	s3WebUiBindingInstanceName   = "e2e-s3-webui"
	s3NoWebUiBindingInstanceName = "e2e-s3-nowebui"

	s3MatreshkaInstanceName = "e2e-s3-mat"
	s3MatreshkaRegistryName = "e2e-s3-mat-registry"

	s3TaskTimeout     = 6 * time.Minute
	s3HttpTimeout     = 30 * time.Second
	s3CounterTimeout  = 90 * time.Second
	s3CounterPoll     = 2 * time.Second
	s3ObjectKey       = "hello.txt"
	s3ObjectBody      = "hello garage"
	s3ObjectMime      = "text/plain"
	s3DefaultRegion   = "garage"
	s3OwnerService    = "e2e-s3-owner-service"
	s3ReadOnlyKeyName = "e2e-read-only"
	s3BucketName      = "e2e-bucket"

	s3RegistryPushImage = "alpine"
	s3RegistryPushRepo  = "e2e/alpine"
	s3RegistryPushTag   = "s3"
)

// S3InstanceSuite exercises S3-as-a-Service (Garage) end to end in plain
// single-node/local_storage mode. CreateS3Instance only enqueues the
// create_s3_instance task; that task deploys Garage (and optionally the
// garage-webui sidecar) and waits for both containers itself, so a DONE task
// is already proof the containers are up.
type S3InstanceSuite struct {
	suite.Suite

	plane Plane
}

// planeName keeps a fixed test name unique per plane: every plane runs in
// parallel against the same Docker engine and the same shared matreshka.
func (s *S3InstanceSuite) planeName(base string) string {
	return base + "-" + string(s.plane.Mode)
}

func (s *S3InstanceSuite) Test_S3Instance_Lifecycle() {
	t := s.T()
	t.Parallel()

	instanceName := s.planeName(s3LifecycleInstanceName)
	ownerService := s.planeName(s3OwnerService)

	ctx := t.Context()

	env := s.plane.NewEnvironment(t)
	dockerClient := env.DockerClient()

	removeS3Instance(dockerClient, instanceName)
	t.Cleanup(func() { removeS3Instance(dockerClient, instanceName) })

	createReq := newCreateS3InstanceRequest(instanceName, true)

	createResp, err := env.S3Client().CreateS3Instance(ctx, createReq)
	require.NoError(t, err)

	waitForS3Task(t, env, createResp.GetEntityId(), createResp.GetAction())

	instance := findS3Instance(t, env, instanceName)
	require.NotNil(t, instance, "expected s3 instance %q in ListS3Instances", instanceName)
	require.NotZero(t, instance.GetS3Port())
	require.NotZero(t, instance.GetWebUiPort())
	require.Equal(t, s3DefaultRegion, instance.GetRegion())
	require.EqualValues(t, 1, instance.GetReplicationFactor())

	serviceReq := newGetServiceRequest(domain.S3ServiceName(instanceName))

	serviceResp, err := env.ServiceApiClient().GetService(ctx, serviceReq)
	require.NoError(t, err, "the garage service must be addressable by its prefixed name")
	require.Equal(t, instanceName, serviceResp.GetAbout().GetOriginalName())

	instanceCreds := getS3InstanceCredentials(t, env, instanceName)
	require.NotEmpty(t, instanceCreds.GetAdminToken())
	require.NotEmpty(t, instanceCreds.GetS3Endpoint())
	require.Equal(t, "http://"+domain.S3ServiceName(instanceName)+":3900", instanceCreds.GetInternalS3Endpoint())
	require.Equal(t, s3DefaultRegion, instanceCreds.GetRegion())
	require.NotEmpty(t, instanceCreds.GetWebUiUrl())
	require.NotEmpty(t, instanceCreds.GetWebUiUsername())
	require.NotEmpty(t, instanceCreds.GetWebUiPassword())

	bucketReq := newCreateS3BucketRequest(instanceName, s3BucketName, ownerService)

	bucketResp, err := env.S3Client().CreateS3Bucket(ctx, bucketReq)
	require.NoError(t, err)
	require.Equal(t, s3BucketName, bucketResp.GetBucket().GetName())

	bucket := findS3Bucket(t, env, instanceName, s3BucketName)
	require.NotNil(t, bucket)
	require.Equal(t, ownerService, bucket.GetOwnerService())
	require.Len(t, bucket.GetAccess(), 1)

	ownerAccess := bucket.GetAccess()[0]
	require.True(t, ownerAccess.GetIsRead())
	require.True(t, ownerAccess.GetIsWrite())

	ownerCreds := getS3KeyCredentials(t, env, instanceName, ownerAccess.GetAccessKeyId())
	require.NotEmpty(t, ownerCreds.GetSecretAccessKey())

	ownerClient := newS3Client(
		t, env, ownerCreds.GetS3Endpoint(), ownerCreds.GetAccessKeyId(), ownerCreds.GetSecretAccessKey(),
	)

	putS3Object(t, ownerClient, s3BucketName)
	require.Equal(t, s3ObjectBody, getS3Object(t, ownerClient, s3BucketName))

	keyReq := newCreateS3KeyRequest(instanceName, s3ReadOnlyKeyName, s3BucketName)

	keyResp, err := env.S3Client().CreateS3Key(ctx, keyReq)
	require.NoError(t, err)
	require.NotEmpty(t, keyResp.GetAccessKeyId())
	require.NotEmpty(t, keyResp.GetSecretAccessKey())

	readOnlyCreds := getS3KeyCredentials(t, env, instanceName, keyResp.GetAccessKeyId())
	require.Equal(t, keyResp.GetSecretAccessKey(), readOnlyCreds.GetSecretAccessKey())

	readOnlyClient := newS3Client(
		t, env, readOnlyCreds.GetS3Endpoint(), readOnlyCreds.GetAccessKeyId(), readOnlyCreds.GetSecretAccessKey(),
	)

	require.Equal(t, s3ObjectBody, getS3Object(t, readOnlyClient, s3BucketName))

	_, putErr := readOnlyClient.PutObject(ctx, s3BucketName, "denied.txt", bytes.NewReader([]byte("x")), 1,
		minio.PutObjectOptions{})
	require.Error(t, putErr, "read-only key must not be able to PutObject")
	require.Equal(t, "AccessDenied", minio.ToErrorResponse(putErr).Code)

	accessReq := newSetS3BucketAccessRequest(instanceName, s3BucketName, keyResp.GetAccessKeyId(), true, true)

	_, err = env.S3Client().SetS3BucketAccess(ctx, accessReq)
	require.NoError(t, err)

	_, putErr = readOnlyClient.PutObject(ctx, s3BucketName, "granted.txt", bytes.NewReader([]byte("x")), 1,
		minio.PutObjectOptions{})
	require.NoError(t, putErr, "key granted write must be able to PutObject")

	assertS3WebUiAnswers(t, env, instanceCreds)

	_, err = env.S3Client().DeleteS3Bucket(ctx, newDeleteS3BucketRequest(instanceName, s3BucketName))
	require.Error(t, err)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))

	deleteKeyReq := &velez_api.DeleteS3Key_Request{
		InstanceName: instanceName,
		AccessKeyId:  keyResp.GetAccessKeyId(),
	}

	_, err = env.S3Client().DeleteS3Key(ctx, deleteKeyReq)
	require.NoError(t, err)

	emptyS3Bucket(t, ownerClient, s3BucketName)

	_, err = env.S3Client().DeleteS3Bucket(ctx, newDeleteS3BucketRequest(instanceName, s3BucketName))
	require.NoError(t, err)

	require.Nil(t, findS3Bucket(t, env, instanceName, s3BucketName), "bucket still listed after delete")

	dropS3Instance(t, env, instanceName)

	require.Nil(t, findS3Instance(t, env, instanceName), "instance still listed after drop")

	credsReq := &velez_api.GetS3InstanceCredentials_Request{Name: instanceName}

	_, err = env.S3Client().GetS3InstanceCredentials(ctx, credsReq)
	require.Error(t, err)
	require.Equal(t, codes.NotFound, status.Code(err))
}

func (s *S3InstanceSuite) Test_S3Instance_Validation() {
	t := s.T()
	t.Parallel()

	instanceName := s.planeName(s3ValidationInstanceName)

	ctx := t.Context()

	env := s.plane.NewEnvironment(t)
	dockerClient := env.DockerClient()

	removeS3Instance(dockerClient, instanceName)
	t.Cleanup(func() { removeS3Instance(dockerClient, instanceName) })

	t.Run("replication factor 2 is rejected", func(t *testing.T) {
		req := newCreateS3InstanceRequest(instanceName, false)
		req.ReplicationFactor = uint32Ptr(2)

		_, err := env.S3Client().CreateS3Instance(ctx, req)
		require.Error(t, err)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("empty name is rejected", func(t *testing.T) {
		req := newCreateS3InstanceRequest("", false)

		_, err := env.S3Client().CreateS3Instance(ctx, req)
		require.Error(t, err)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("invalid names are rejected", func(t *testing.T) {
		for _, name := range []string{"Upper", "with_underscore", "-leading", "trailing-", "has space"} {
			req := newCreateS3InstanceRequest(name, false)

			_, err := env.S3Client().CreateS3Instance(ctx, req)
			require.Error(t, err, "name %q must be rejected", name)
			require.Equal(t, codes.InvalidArgument, status.Code(err), "name %q", name)
		}
	})

	t.Run("duplicate name is rejected", func(t *testing.T) {
		req := newCreateS3InstanceRequest(instanceName, false)

		resp, err := env.S3Client().CreateS3Instance(ctx, req)
		require.NoError(t, err)

		waitForS3Task(t, env, resp.GetEntityId(), resp.GetAction())

		_, err = env.S3Client().CreateS3Instance(ctx, req)
		require.Error(t, err)
		require.Equal(t, codes.AlreadyExists, status.Code(err))

		dropS3Instance(t, env, instanceName)
	})
}

func (s *S3InstanceSuite) Test_Registry_On_S3() {
	t := s.T()
	t.Parallel()

	instanceName := s.planeName(s3RegistryInstanceName)
	registryName := s.planeName(s3RegistryServiceName)

	env := s.plane.NewEnvironment(t)
	dockerClient := env.DockerClient()

	cleanup := func() {
		removeContainerRegistryInstance(dockerClient, registryName)
		removeS3Instance(dockerClient, instanceName)
	}

	cleanup()
	t.Cleanup(cleanup)

	runRegistryOnS3(t, env, dockerClient, instanceName, registryName, func(*testing.T) {})
}

// Test_Registry_On_S3_Matreshka runs the same registry-on-S3 flow with
// matreshka present: the registry's S3 env must be written into matreshka
// under the service's config name and reach the container from there.
func (s *S3InstanceSuite) Test_Registry_On_S3_Matreshka() {
	t := s.T()
	t.Parallel()

	instanceName := s.planeName(s3MatreshkaInstanceName)
	registryName := s.planeName(s3MatreshkaRegistryName)

	env := s.plane.NewEnvironment(t, WithMatreshka())
	dockerClient := env.DockerClient()

	cleanup := func() {
		removeContainerRegistryInstance(dockerClient, registryName)
		removeS3Instance(dockerClient, instanceName)
	}

	cleanup()
	t.Cleanup(cleanup)

	configName := registryServiceName(registryName)

	matreshkaClient := env.MatreshkaClient(t)

	t.Cleanup(func() {
		deleteReq := &matreshka_api.DeleteConfig_Request{ConfigName: configName}

		_, _ = matreshkaClient.DeleteConfig(context.Background(), deleteReq)
	})

	verify := func(t *testing.T) {
		t.Helper()

		assertRegistryS3EnvInMatreshka(t, env, instanceName, registryName, configName)
		assertRegistryS3EnvInContainer(t, dockerClient, instanceName, registryName, configName)
	}

	runRegistryOnS3(t, env, dockerClient, instanceName, registryName, verify)
}

func (s *S3InstanceSuite) Test_S3Instance_WebUiSidecar() {
	t := s.T()
	t.Parallel()

	instanceName := s.planeName(s3WebUiBindingInstanceName)

	env := s.plane.NewEnvironment(t)
	dockerClient := env.DockerClient()

	removeS3Instance(dockerClient, instanceName)
	t.Cleanup(func() { removeS3Instance(dockerClient, instanceName) })

	createS3Instance(t, env, instanceName, true)

	sidecarInspected := requireWebUiSidecarJoined(t, dockerClient, instanceName)
	require.Equal(t, strconv.Itoa(domain.S3WebUiContainerPort), sidecarInspected.Config.Labels[labels.WebUiPortLabel])

	instance := findS3Instance(t, env, instanceName)
	require.NotNil(t, instance)
	require.NotZero(t, instance.GetWebUiPort())
	requireWebUiPortPublishedAs(t, dockerClient, instanceName, instance.GetWebUiPort())

	sidecar := findServiceSidecar(t, env, domain.S3ServiceName(instanceName), domain.S3WebUiServiceName(instanceName))
	require.NotNil(t, sidecar, "web ui container must be listed as a sidecar of the s3 root service")
	require.NotEmpty(t, sidecar.GetImageName())

	requireNoWebUiService(t, env, instanceName)
	requireNotListedAsSmerdByName(t, env, domain.S3WebUiServiceName(instanceName))

	instanceLabels := listedServiceLabels(t, env, domain.S3ServiceName(instanceName))
	require.Contains(t, instanceLabels, domain.LabelServiceS3)
	require.NotContains(t, instanceLabels, domain.ResourceLabel("web_ui"))

	require.Equal(t, instanceName, listedServiceDisplayName(t, env, domain.S3ServiceName(instanceName)))

	creds := getS3InstanceCredentials(t, env, instanceName)
	requireWebUiUrlPort(t, creds, instance.GetWebUiPort())

	requireWebUiReachesGarage(t, env, creds)
	requireWebUiRejectsAnonymousApi(t, env, creds)

	dropS3Instance(t, env, instanceName)

	requireNoContainersOfService(t, dockerClient, domain.S3ServiceName(instanceName))
}

func (s *S3InstanceSuite) Test_S3Instance_NoWebUiSidecar() {
	t := s.T()
	t.Parallel()

	instanceName := s.planeName(s3NoWebUiBindingInstanceName)

	env := s.plane.NewEnvironment(t)
	dockerClient := env.DockerClient()

	removeS3Instance(dockerClient, instanceName)
	t.Cleanup(func() { removeS3Instance(dockerClient, instanceName) })

	createS3Instance(t, env, instanceName, false)

	sidecar := findServiceSidecar(t, env, domain.S3ServiceName(instanceName), domain.S3WebUiServiceName(instanceName))
	require.Nil(t, sidecar, "instance without web ui must not list a web ui sidecar")

	_, err := dockerClient.ContainerInspect(t.Context(), domain.S3WebUiServiceName(instanceName))
	require.True(t, client.IsErrNotFound(err), "no web ui container expected, got: %v", err)

	requireWebUiNotPublishedByGarage(t, dockerClient, instanceName)

	instance := findS3Instance(t, env, instanceName)
	require.NotNil(t, instance)
	require.Zero(t, instance.GetWebUiPort())

	dropS3Instance(t, env, instanceName)

	requireNoContainersOfService(t, dockerClient, domain.S3ServiceName(instanceName))
}

func Test_S3Instance(t *testing.T) {
	t.Parallel()
	RunPlaneSuite(t, Planes, func(plane Plane) suite.TestingSuite {
		return &S3InstanceSuite{plane: plane}
	})
}

func runRegistryOnS3(
	t *testing.T,
	env *TestEnvironment,
	dockerClient client.APIClient,
	s3InstanceName, registryName string,
	verifyDeployed func(t *testing.T),
) {
	t.Helper()

	ctx := t.Context()

	s3Resp, err := env.S3Client().CreateS3Instance(ctx, newCreateS3InstanceRequest(s3InstanceName, false))
	require.NoError(t, err)

	waitForS3Task(t, env, s3Resp.GetEntityId(), s3Resp.GetAction())

	registryReq := newCreateRegistryOnS3Request(registryName, s3InstanceName)

	_, err = env.ContainerRegistryClient().CreateRegistryInstance(ctx, registryReq)
	require.NoError(t, err)

	waitForRegistryInstanceDeploy(t, env, registryName, false)

	registryServiceName := registryServiceName(registryName)

	instance := findRegistryInstance(t, env, registryServiceName)
	require.NotNil(t, instance)
	require.Equal(t, s3InstanceName, instance.GetS3Instance())
	require.Equal(t, registryName, instance.GetS3Bucket())

	verifyDeployed(t)

	credsReq := &velez_api.GetRegistryInstanceCredentials_Request{Name: registryServiceName}

	credsResp, err := env.ContainerRegistryClient().GetRegistryInstanceCredentials(ctx, credsReq)
	require.NoError(t, err)

	pushImageToRegistry(t, dockerClient, instance.GetPort(), credsResp.GetUsername(), credsResp.GetPassword())

	require.Eventually(t, func() bool {
		bucket := findS3Bucket(t, env, s3InstanceName, registryName)

		return bucket != nil && bucket.GetObjectCount() > 0
	}, s3CounterTimeout, s3CounterPoll, "registry blobs never showed up in bucket %q", registryName)

	_, err = env.S3Client().DropS3Instance(ctx, &velez_api.DropS3Instance_Request{Name: s3InstanceName})
	require.Error(t, err)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))

	dropRegistryInstanceAndAwait(t, env, registryServiceName)

	dropS3Instance(t, env, s3InstanceName)
}

func wantRegistryS3Env(s3InstanceName, bucketName string) map[string]string {
	return map[string]string{
		domain.RegistryStorageEnv:            domain.RegistryStorageS3Value,
		domain.RegistryStorageS3BucketEnv:    bucketName,
		domain.RegistryStorageS3RegionEnv:    s3DefaultRegion,
		domain.RegistryStorageS3PathStyleEnv: "true",
		domain.RegistryStorageS3EndpointEnv:  "http://" + domain.S3ServiceName(s3InstanceName) + ":3900",
	}
}

func assertRegistryS3EnvInMatreshka(t *testing.T, env *TestEnvironment, s3InstanceName, registryName, configName string) {
	t.Helper()

	req := &matreshka_api.GetConfigNode_Request{ConfigName: configName, Version: "master"}

	resp, err := env.MatreshkaClient(t).GetConfigNodes(t.Context(), req)
	require.NoError(t, err, "registry S3 env must be stored in matreshka under %q", configName)

	stored := make(map[string]string)
	collectMatreshkaLeaves(resp.GetRoot(), stored)

	for key, want := range wantRegistryS3Env(s3InstanceName, registryName) {
		require.Equal(t, want, stored[key], "matreshka value of %s", key)
	}

	require.NotEmpty(t, stored[domain.RegistryStorageS3AccessKeyEnv])
	require.NotContains(t, stored, domain.RegistryStorageS3SecretKeyEnv, "the S3 secret key must never be stored in matreshka")
}

func assertRegistryS3EnvInContainer(
	t *testing.T, dockerClient client.APIClient, s3InstanceName, registryName, containerName string,
) {
	t.Helper()

	info, err := dockerClient.ContainerInspect(t.Context(), containerName)
	require.NoError(t, err)

	for key, want := range wantRegistryS3Env(s3InstanceName, registryName) {
		require.Contains(t, info.Config.Env, key+"="+want)
	}

	var hasSecret bool

	for _, pair := range info.Config.Env {
		hasSecret = hasSecret || strings.HasPrefix(pair, domain.RegistryStorageS3SecretKeyEnv+"=")
	}

	require.True(t, hasSecret, "the S3 secret key must still reach the container")
}

func collectMatreshkaLeaves(node *matreshka_api.Node, out map[string]string) {
	if node == nil {
		return
	}

	if node.GetName() != "" && node.Value != nil {
		out[node.GetName()] = node.GetValue()
	}

	for _, inner := range node.GetInnerNodes() {
		collectMatreshkaLeaves(inner, out)
	}
}

func pushImageToRegistry(t *testing.T, dockerClient client.APIClient, port uint32, username, password string) {
	t.Helper()

	ctx := t.Context()

	registryHost := "localhost:" + strconv.Itoa(int(port))
	targetRef := registryHost + "/" + s3RegistryPushRepo + ":" + s3RegistryPushTag

	err := dockerClient.ImageTag(ctx, s3RegistryPushImage, targetRef)
	require.NoError(t, err)

	pushOpts := newPushOptions(t, username, password)

	reader, err := dockerClient.ImagePush(ctx, targetRef, pushOpts)
	require.NoError(t, err)

	defer func() { _ = reader.Close() }()

	output, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.NotContains(t, string(output), `"errorDetail"`, "docker push failed: %s", string(output))
}

func waitForS3Task(t *testing.T, env *TestEnvironment, entityId, action string) {
	t.Helper()

	require.NotEmpty(t, entityId)
	require.Contains(t, []string{jobs.CreateS3InstanceAction, jobs.DropS3InstanceAction}, action)

	task := env.AwaitTask(t, entityId, action)

	require.Equal(t, velez_api.TaskStatus_DONE, task.GetStatus(),
		"%s task for %q error: %s", action, entityId, task.GetError())
}

func createS3Instance(t *testing.T, env *TestEnvironment, instanceName string, enableWebUi bool) {
	t.Helper()

	createReq := newCreateS3InstanceRequest(instanceName, enableWebUi)

	createResp, err := env.S3Client().CreateS3Instance(t.Context(), createReq)
	require.NoError(t, err)

	waitForS3Task(t, env, createResp.GetEntityId(), createResp.GetAction())
}

func findServiceSidecar(
	t *testing.T, env *TestEnvironment, serviceName, containerName string,
) *velez_api.ServiceSidecar {
	t.Helper()

	resp, err := env.ServiceApiClient().GetService(t.Context(), newGetServiceRequest(serviceName))
	require.NoError(t, err)

	for _, sidecar := range resp.GetSidecars() {
		if strings.TrimPrefix(sidecar.GetContainerName(), "/") == containerName {
			return sidecar
		}
	}

	return nil
}

func findS3Instance(t *testing.T, env *TestEnvironment, name string) *velez_api.S3Instance {
	t.Helper()

	listResp, err := env.S3Client().ListS3Instances(t.Context(), &velez_api.ListS3Instances_Request{})
	require.NoError(t, err)

	for _, instance := range listResp.GetInstances() {
		if instance.GetName() == name {
			return instance
		}
	}

	return nil
}

func findS3Bucket(t *testing.T, env *TestEnvironment, instanceName, bucketName string) *velez_api.S3Bucket {
	t.Helper()

	listReq := &velez_api.ListS3Buckets_Request{InstanceName: instanceName}

	listResp, err := env.S3Client().ListS3Buckets(t.Context(), listReq)
	require.NoError(t, err)

	for _, bucket := range listResp.GetBuckets() {
		if bucket.GetName() == bucketName {
			return bucket
		}
	}

	return nil
}

func getS3InstanceCredentials(
	t *testing.T, env *TestEnvironment, name string,
) *velez_api.GetS3InstanceCredentials_Response {
	t.Helper()

	req := &velez_api.GetS3InstanceCredentials_Request{Name: name}

	resp, err := env.S3Client().GetS3InstanceCredentials(t.Context(), req)
	require.NoError(t, err)

	return resp
}

func getS3KeyCredentials(
	t *testing.T, env *TestEnvironment, instanceName, accessKeyId string,
) *velez_api.GetS3KeyCredentials_Response {
	t.Helper()

	req := &velez_api.GetS3KeyCredentials_Request{InstanceName: instanceName, AccessKeyId: accessKeyId}

	resp, err := env.S3Client().GetS3KeyCredentials(t.Context(), req)
	require.NoError(t, err)

	return resp
}

func dropS3Instance(t *testing.T, env *TestEnvironment, name string) {
	t.Helper()

	dropReq := &velez_api.DropS3Instance_Request{Name: name}

	dropResp, err := env.S3Client().DropS3Instance(t.Context(), dropReq)
	require.NoError(t, err)

	waitForS3Task(t, env, dropResp.GetEntityId(), dropResp.GetAction())
}

func newCreateS3InstanceRequest(name string, enableWebUi bool) *velez_api.CreateS3Instance_Request {
	return &velez_api.CreateS3Instance_Request{Name: name, EnableWebUi: enableWebUi}
}

func newCreateS3BucketRequest(instanceName, bucketName, ownerService string) *velez_api.CreateS3Bucket_Request {
	return &velez_api.CreateS3Bucket_Request{
		InstanceName: instanceName,
		BucketName:   bucketName,
		OwnerService: &ownerService,
	}
}

func newDeleteS3BucketRequest(instanceName, bucketName string) *velez_api.DeleteS3Bucket_Request {
	return &velez_api.DeleteS3Bucket_Request{InstanceName: instanceName, BucketName: bucketName}
}

func newCreateS3KeyRequest(instanceName, keyName, bucketName string) *velez_api.CreateS3Key_Request {
	access := &velez_api.S3BucketAccess{BucketName: bucketName, IsRead: true}

	return &velez_api.CreateS3Key_Request{
		InstanceName: instanceName,
		KeyName:      keyName,
		Access:       []*velez_api.S3BucketAccess{access},
	}
}

func newSetS3BucketAccessRequest(
	instanceName, bucketName, accessKeyId string, isRead, isWrite bool,
) *velez_api.SetS3BucketAccess_Request {
	access := &velez_api.S3BucketAccess{
		BucketName:  bucketName,
		AccessKeyId: accessKeyId,
		IsRead:      isRead,
		IsWrite:     isWrite,
	}

	return &velez_api.SetS3BucketAccess_Request{InstanceName: instanceName, Access: access}
}

func newCreateRegistryOnS3Request(name, s3InstanceName string) *velez_api.CreateRegistryInstance_Request {
	storage := &velez_api.RegistryS3Storage{InstanceName: s3InstanceName}

	return &velez_api.CreateRegistryInstance_Request{Name: name, S3Storage: storage}
}

func newPushOptions(t *testing.T, username, password string) image.PushOptions {
	t.Helper()

	authConfig := registry.AuthConfig{Username: username, Password: password}

	encoded, err := registry.EncodeAuthConfig(authConfig)
	require.NoError(t, err)

	return image.PushOptions{RegistryAuth: encoded}
}

func uint32Ptr(value uint32) *uint32 {
	return &value
}

// newS3Client dials a Garage S3 endpoint as reported by Velez through the
// environment's DinD dialer.
func newS3Client(t *testing.T, env *TestEnvironment, endpoint, accessKeyId, secretAccessKey string) *minio.Client {
	t.Helper()

	s3Client, err := minio.New(endpointHostPort(t, endpoint), &minio.Options{
		Creds:     credentials.NewStaticV4(accessKeyId, secretAccessKey, ""),
		Region:    s3DefaultRegion,
		Secure:    false,
		Transport: env.DindTransport(),
	})
	require.NoError(t, err)

	return s3Client
}

// requireWebUiUrlPort: Velez addresses the web ui container by name on its own port.
func requireWebUiUrlPort(t *testing.T, creds *velez_api.GetS3InstanceCredentials_Response, _ uint32) {
	t.Helper()

	expectedPort := strconv.Itoa(domain.S3WebUiContainerPort)

	require.Contains(t, creds.GetWebUiUrl(), ":"+expectedPort, "the web ui url must carry the port Velez reaches it on")
}

func endpointHostPort(t *testing.T, endpoint string) string {
	t.Helper()

	parsed, err := url.Parse(endpoint)
	require.NoError(t, err)
	require.NotEmpty(t, parsed.Port(), "endpoint %q has no port", endpoint)

	return parsed.Host
}

func putS3Object(t *testing.T, s3Client *minio.Client, bucketName string) {
	t.Helper()

	body := []byte(s3ObjectBody)
	opts := minio.PutObjectOptions{ContentType: s3ObjectMime}

	_, err := s3Client.PutObject(t.Context(), bucketName, s3ObjectKey, bytes.NewReader(body), int64(len(body)), opts)
	require.NoError(t, err)
}

func getS3Object(t *testing.T, s3Client *minio.Client, bucketName string) string {
	t.Helper()

	object, err := s3Client.GetObject(t.Context(), bucketName, s3ObjectKey, minio.GetObjectOptions{})
	require.NoError(t, err)

	defer func() { _ = object.Close() }()

	body, err := io.ReadAll(object)
	require.NoError(t, err)

	return string(body)
}

func emptyS3Bucket(t *testing.T, s3Client *minio.Client, bucketName string) {
	t.Helper()

	ctx := t.Context()

	listOpts := minio.ListObjectsOptions{Recursive: true}

	for object := range s3Client.ListObjects(ctx, bucketName, listOpts) {
		require.NoError(t, object.Err)

		err := s3Client.RemoveObject(ctx, bucketName, object.Key, minio.RemoveObjectOptions{})
		require.NoError(t, err)
	}
}

func assertS3WebUiAnswers(t *testing.T, env *TestEnvironment, creds *velez_api.GetS3InstanceCredentials_Response) {
	t.Helper()

	hostAddr := endpointHostPort(t, creds.GetWebUiUrl())

	ctx, cancel := context.WithTimeout(t.Context(), s3HttpTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+hostAddr+"/", nil)
	require.NoError(t, err)

	req.SetBasicAuth(creds.GetWebUiUsername(), creds.GetWebUiPassword())

	resp, err := env.DindHttpClient().Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	require.Equal(t, http.StatusOK, resp.StatusCode)
}

// removeS3Instance force-removes the Garage container, its web UI sidecar and
// the instance's network and volumes, ignoring "no such ..." - mirrors
// removeContainerRegistryInstance.
func removeS3Instance(dockerClient client.APIClient, name string) {
	ctx := context.Background()
	removeOpts := container.RemoveOptions{Force: true}

	_ = dockerClient.ContainerRemove(ctx, domain.S3ServiceName(name), removeOpts)
	_ = dockerClient.ContainerRemove(ctx, domain.S3WebUiServiceName(name), removeOpts)
	_ = dockerClient.VolumeRemove(ctx, domain.S3MetaVolumeName(name), true)
	_ = dockerClient.VolumeRemove(ctx, domain.S3DataVolumeName(name), true)
	_ = dockerClient.NetworkRemove(ctx, domain.S3NetworkName(name))
}

//nolint:tparallel // Mode subtests share one backend and its configured port pool.
func (s *S3InstanceSuite) Test_S3Instance_Publishing() {
	t := s.T()
	t.Parallel()

	env := s.plane.NewEnvironment(t)
	explicit := uint32(env.Cfg.Environment.AvailablePorts[0]) //nolint:gosec

	for _, tc := range publishingCases(explicit) {
		t.Run(tc.name, func(t *testing.T) {
			name := publishingInstanceName("s3-pub", s.plane.Mode, tc.name)
			serviceName := domain.S3ServiceName(name)

			t.Cleanup(func() { removeS3Instance(env.DockerClient(), name) })

			req := &velez_api.CreateS3Instance_Request{
				Name: name, IsPortPublished: proto.Bool(tc.isPublished), ExposeToPort: tc.requested,
				EnableWebUi: !tc.isPublished,
			}
			resp, err := env.S3Client().CreateS3Instance(t.Context(), req)
			require.NoError(t, err)
			waitForS3Task(t, env, resp.GetEntityId(), resp.GetAction())

			requirePublishingBinding(t, env, serviceName, "3900/tcp", tc)
			requirePublishingBinding(t, env, serviceName, "3903/tcp", publishingCase{isPublished: true})
			requirePublishingBinding(t, env, serviceName, s3WebUiBinding, publishingCase{isPublished: req.GetEnableWebUi()})

			creds := getS3InstanceCredentials(t, env, name)
			internal := "http://" + serviceName + ":3900"
			require.Equal(t, internal, creds.GetInternalS3Endpoint())
			require.Equal(t, tc.isPublished, creds.GetS3Endpoint() != "")
			require.Equal(t, req.GetEnableWebUi(), creds.GetWebUiUrl() != "")

			bucket := newCreateS3BucketRequest(name, s3BucketName, s.planeName(s3OwnerService))
			bucketResp, err := env.S3Client().CreateS3Bucket(t.Context(), bucket)
			require.NoError(t, err)

			access := bucketResp.GetBucket().GetAccess()
			require.Len(t, access, 1)

			key := getS3KeyCredentials(t, env, name, access[0].GetAccessKeyId())
			require.Equal(t, internal, key.GetInternalS3Endpoint())
			require.Equal(t, tc.isPublished, key.GetS3Endpoint() != "")

			client := newS3Client(t, env, internal, key.GetAccessKeyId(), key.GetSecretAccessKey())
			putS3Object(t, client, s3BucketName)
			require.Equal(t, s3ObjectBody, getS3Object(t, client, s3BucketName))
		})
	}
}

func (s *S3InstanceSuite) Test_S3Instance_RetriesAfterDockerBindConflict() {
	t := s.T()
	t.Parallel()

	env := s.plane.NewEnvironment(t)
	port := env.Cfg.Environment.AvailablePorts[0]
	name := publishingInstanceName("s3-retry", s.plane.Mode, "off")

	t.Cleanup(func() { removeS3Instance(env.DockerClient(), name) })

	rawFixture := bindPublishingFixture(t, env, name+"-bind", port)
	req := &velez_api.CreateS3Instance_Request{
		Name: name, IsPortPublished: proto.Bool(true), ExposeToPort: proto.Uint32(uint32(port)), //nolint:gosec
	}
	resp, err := env.S3Client().CreateS3Instance(t.Context(), req)
	require.NoError(t, err)

	task := env.AwaitTask(t, resp.GetEntityId(), resp.GetAction())
	require.Equal(t, velez_api.TaskStatus_FAILED, task.GetStatus(), task.GetError())
	require.Contains(t, task.GetError(), "Port "+strconv.Itoa(port)+" is already in use")

	remove := container.RemoveOptions{Force: true}

	err = env.DockerClient().ContainerRemove(t.Context(), rawFixture, remove)
	require.NoError(t, err)

	req.IsPortPublished = proto.Bool(false)
	req.ExposeToPort = nil
	resp, err = env.S3Client().CreateS3Instance(t.Context(), req)
	require.NoError(t, err)
	waitForS3Task(t, env, resp.GetEntityId(), resp.GetAction())
	requirePublishingBinding(t, env, domain.S3ServiceName(name), "3900/tcp", publishingCase{})
}
