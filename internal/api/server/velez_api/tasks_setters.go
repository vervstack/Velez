package velez_api

// protoc-gen-go only emits Get* accessors, never Set*. These hand-written
// companions let jobs in internal/jobs mutate a task's persisted context
// through narrow accessor interfaces instead of a concrete struct type.

func (x *CreateSmerdTaskPayload) SetRequest(v *CreateSmerd_Request) {
	x.Request = v
}

func (x *CreateSmerdTaskPayload) SetImageId(v string) {
	x.ImageId = &v
}

func (x *CreateSmerdTaskPayload) SetContainerId(v string) {
	x.ContainerId = &v
}

func (x *CreateSmerdTaskPayload) SetImageLabels(v map[string]string) {
	x.ImageLabels = v
}

func (x *CreateSmerdTaskPayload) SetImageTags(v []string) {
	x.ImageTags = v
}

func (x *CreateSmerdTaskPayload) SetImageExposedPorts(v []string) {
	x.ImageExposedPorts = v
}

func (x *CreateSmerdTaskPayload) SetPathToFiles(v map[string][]byte) {
	x.PathToFiles = v
}

func (x *AssembleConfigTaskPayload) SetImageLabels(v map[string]string) {
	x.ImageLabels = v
}

func (x *AssembleConfigTaskPayload) SetImageTags(v []string) {
	x.ImageTags = v
}

func (x *AssembleConfigTaskPayload) SetContainerId(v string) {
	x.ContainerId = &v
}

func (x *AssembleConfigTaskPayload) SetConfigName(v string) {
	x.ConfigName = &v
}

func (x *AssembleConfigTaskPayload) SetConfigVersion(v string) {
	x.ConfigVersion = &v
}

func (x *AssembleConfigTaskPayload) SetConfType(v string) {
	x.ConfType = &v
}

func (x *AssembleConfigTaskPayload) SetConfigFormat(v ConfigFormat) {
	x.ConfigFormat = &v
}

func (x *AssembleConfigTaskPayload) SetContentRaw(v []byte) {
	x.ContentRaw = v
}

func (x *AssembleConfigTaskPayload) SetContent(v []byte) {
	x.Content = v
}

func (x *CopyToVolumeTaskPayload) SetContainerId(v string) {
	x.ContainerId = &v
}

func (x *ConnectServiceToVpnTaskPayload) SetNamespaceId(v string) {
	x.NamespaceId = &v
}

func (x *ConnectServiceToVpnTaskPayload) SetClientKey(v string) {
	x.ClientKey = &v
}

func (x *ConnectServiceToVpnTaskPayload) SetLoginServerUrl(v string) {
	x.LoginServerUrl = &v
}

func (x *ConnectServiceToVpnTaskPayload) SetContainerId(v string) {
	x.ContainerId = &v
}

func (x *EnableStatefullTaskPayload) SetRootPwd(v string) {
	x.RootPwd = &v
}

func (x *EnableStatefullTaskPayload) SetUserPwd(v string) {
	x.UserPwd = &v
}

func (x *EnableStatefullTaskPayload) SetContainerId(v string) {
	x.ContainerId = &v
}

func (x *EnableStatefullTaskPayload) SetRootDsn(v string) {
	x.RootDsn = &v
}

func (x *UpgradeSmerdTaskPayload) SetRequest(v *CreateSmerd_Request) {
	x.Request = v
}

func (x *UpgradeSmerdTaskPayload) SetOldContainerId(v string) {
	x.OldContainerId = &v
}

func (x *UpgradeSmerdTaskPayload) SetImageLabels(v map[string]string) {
	x.ImageLabels = v
}

func (x *UpgradeSmerdTaskPayload) SetImageTags(v []string) {
	x.ImageTags = v
}

func (x *UpgradeSmerdTaskPayload) SetContainerId(v string) {
	x.ContainerId = &v
}

func (x *UpgradeSmerdTaskPayload) SetSidecarContainerNames(v []string) {
	x.SidecarContainerNames = v
}

func (x *DropSmerdTaskPayload) SetRequest(v *DropSmerd_Request) {
	x.Request = v
}

func (x *DropSmerdTaskPayload) AppendFailed(v *DropSmerd_Response_Error) {
	x.Failed = append(x.Failed, v)
}

func (x *DropSmerdTaskPayload) AppendSuccessful(v string) {
	x.Successful = append(x.Successful, v)
}

func (x *CreateRegistryInstanceTaskPayload) SetRequest(v *CreateRegistryInstance_Request) {
	x.Request = v
}

func (x *CreateRegistryInstanceTaskPayload) SetUsername(v string) {
	x.Username = &v
}

func (x *CreateRegistryInstanceTaskPayload) SetPassword(v string) {
	x.Password = &v
}

func (x *CreateRegistryInstanceTaskPayload) SetContainerId(v string) {
	x.ContainerId = &v
}

func (x *CreateRegistryInstanceTaskPayload) SetExposedPort(v uint32) {
	x.ExposedPort = &v
}

func (x *CreateRegistryInstanceTaskPayload) SetUiExposedPort(v uint32) {
	x.UiExposedPort = &v
}

func (x *CreateRunnerTaskPayload) SetRequest(v *CreateRunner_Request) {
	x.Request = v
}

func (x *CreateRunnerTaskPayload) SetRegistrationToken(v string) {
	x.RegistrationToken = &v
}

func (x *CreateRunnerTaskPayload) SetDeployBaselineTaskId(v int64) {
	x.DeployBaselineTaskId = &v
}

func (x *CreateRunnerTaskPayload) SetGitlabRunnerId(v int64) {
	x.GitlabRunnerId = &v
}

func (x *CreateRegistryInstanceTaskPayload) SetDeployBaselineTaskId(v int64) {
	x.DeployBaselineTaskId = &v
}

func (x *CreateRegistryInstanceTaskPayload) HasDeployBaselineTaskId() bool {
	return x.DeployBaselineTaskId != nil
}

func (x *CreateRunnerTaskPayload) HasDeployBaselineTaskId() bool {
	return x.DeployBaselineTaskId != nil
}

func (x *CreateRunnerTaskPayload) ClearRegistrationToken() {
	x.RegistrationToken = nil
}

func (x *RegisterContainerTaskPayload) SetContainerName(v string) {
	x.ContainerName = v
}

func (x *RegisterContainerTaskPayload) SetImageName(v string) {
	x.ImageName = v
}

func (x *RegisterContainerTaskPayload) SetServiceId(v int64) {
	x.ServiceId = v
}

func (x *RegisterContainerTaskPayload) SetPgSuperuser(v string) {
	x.PgSuperuser = v
}

func (x *RegisterContainerTaskPayload) SetRegistryUsername(v string) {
	x.RegistryUsername = v
}

func (x *RegisterContainerTaskPayload) SetServiceName(v string) {
	x.ServiceName = v
}

func (x *RegisterContainerTaskPayload) SetSidecarContainerNames(v []string) {
	x.SidecarContainerNames = v
}

func (x *RegisterContainerTaskPayload) SetIsRootRegistered(v bool) {
	x.IsRootRegistered = v
}

func (x *RegisterContainerTaskPayload) SetRootContainerName(v string) {
	x.RootContainerName = v
}

func (x *RegisterContainerTaskPayload) SetPreviousRootContainerName(v string) {
	x.PreviousRootContainerName = v
}

func (x *RegisterContainerTaskPayload) SetSwitchedServiceContainerId(v string) {
	x.SwitchedServiceContainerId = v
}

func (x *CreateHaproxyInstanceTaskPayload) SetDeployBaselineTaskId(v int64) {
	x.DeployBaselineTaskId = &v
}

func (x *CreateHaproxyInstanceTaskPayload) HasDeployBaselineTaskId() bool {
	return x.DeployBaselineTaskId != nil
}

func (x *BootstrapVcnSidecarTaskPayload) SetContainerId(v string) {
	x.ContainerId = v
}

func (x *CreateWebServerTaskPayload) SetDeployBaselineTaskId(v int64) {
	x.DeployBaselineTaskId = &v
}

func (x *CreateWebServerTaskPayload) HasDeployBaselineTaskId() bool {
	return x.DeployBaselineTaskId != nil
}

func (x *CreatePgInstanceTaskPayload) SetDeployBaselineTaskId(v int64) {
	x.DeployBaselineTaskId = &v
}

func (x *CreatePgInstanceTaskPayload) HasDeployBaselineTaskId() bool {
	return x.DeployBaselineTaskId != nil
}

func (x *CreateS3InstanceTaskPayload) SetDeployBaselineTaskId(v int64) {
	x.DeployBaselineTaskId = &v
}

func (x *CreateS3InstanceTaskPayload) HasDeployBaselineTaskId() bool {
	return x.DeployBaselineTaskId != nil
}

func (x *CreateCouchdbInstanceTaskPayload) SetDeployBaselineTaskId(v int64) {
	x.DeployBaselineTaskId = &v
}

func (x *CreateCouchdbInstanceTaskPayload) HasDeployBaselineTaskId() bool {
	return x.DeployBaselineTaskId != nil
}

func (x *CreateRedisInstanceTaskPayload) SetDeployBaselineTaskId(v int64) {
	x.DeployBaselineTaskId = &v
}

func (x *CreateRedisInstanceTaskPayload) HasDeployBaselineTaskId() bool {
	return x.DeployBaselineTaskId != nil
}

func (x *AddRedisNodeTaskPayload) SetDeployBaselineTaskId(v int64) {
	x.DeployBaselineTaskId = &v
}

func (x *AddRedisNodeTaskPayload) HasDeployBaselineTaskId() bool {
	return x.DeployBaselineTaskId != nil
}
