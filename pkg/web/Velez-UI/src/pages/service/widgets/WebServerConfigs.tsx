import CollapsibleListSection from "@/components/CollapsibleListSection/CollapsibleListSection.tsx"
import {ChangeEvent, useEffect, useState} from "react"

import cls from "@/pages/service/widgets/WebServerConfigs.module.css"
import {Toast, useToaster} from "@/app/hooks/toaster/Toaster.ts"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useEnvironmentStore} from "@/app/hooks/environment/Environment.ts"
import WebServerProxyDialog from "@/dialogs/WebServerProxyDialog/WebServerProxyDialog.tsx"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import WebServerReloadErrorDialog from "@/dialogs/WebServerReloadErrorDialog/WebServerReloadErrorDialog.tsx"
import {WebServerConfigFile, WebServerConfigSaveMode} from "@/app/api/velez/webserver_api.pb"
import {
    useCreateWebServerSiteMutation,
    useGetWebServerConfigQuery,
    useListWebServerConfigsQuery,
    usePutWebServerConfigMutation,
    useReloadWebServerMutation,
    useSetWebServerSiteEnabledMutation,
} from "@/processes/queries/webserver.ts"

interface Props {
    serviceName: string
}

const NEW_SITE_TEMPLATE = `server {
    listen 80;
    server_name example.test;

    location / {
        return 200 "hello\\n";
    }
}
`

export default function WebServerConfigs({serviceName}: Props) {
    const environment = useEnvironmentStore(state => state.selectedEnvironment)
    const toaster = useToaster()
    const {OpenDialog, CloseDialog} = useDialog()

    const configsQuery = useListWebServerConfigsQuery(serviceName)
    const putConfig = usePutWebServerConfigMutation()
    const createSite = useCreateWebServerSiteMutation()
    const setSiteEnabled = useSetWebServerSiteEnabledMutation()
    const reloadWebServer = useReloadWebServerMutation()

    const [selectedFile, setSelectedFile] = useState("")
    const [editorContent, setEditorContent] = useState("")
    const [savedContent, setSavedContent] = useState("")
    const [validationError, setValidationError] = useState("")
    const [isNewSiteOpen, setIsNewSiteOpen] = useState(false)
    const [newSiteName, setNewSiteName] = useState("")
    const [newSiteContent, setNewSiteContent] = useState(NEW_SITE_TEMPLATE)

    const selectedEntry = (configsQuery.data?.files ?? []).find((f) => f.fileName === selectedFile)
    const isBaseSelected = selectedEntry?.isBase ?? false
    const configQuery = useGetWebServerConfigQuery(serviceName, selectedFile)

    useEffect(function syncLoadedConfig() {
        if (!configQuery.data) return

        const content = configQuery.data.content ?? ""
        setEditorContent(content)
        setSavedContent(content)
        setValidationError("")
    }, [configQuery.data])

    function handleSelectFile(fileName: string) {
        setSelectedFile(fileName)
        setEditorContent("")
        setSavedContent("")
        setValidationError("")
    }

    function handleEditorChange(e: ChangeEvent<HTMLTextAreaElement>) {
        setEditorContent(e.target.value)
        setValidationError("")
    }

    function openReloadErrorDialog(output: string) {
        OpenDialog(
            <WebServerReloadErrorDialog
                serviceName={serviceName}
                output={output}
                onClose={CloseDialog}
            />
        )
    }

    async function saveConfig(saveMode: WebServerConfigSaveMode) {
        setValidationError("")

        try {
            await putConfig.mutateAsync({name: serviceName, fileName: selectedFile, content: editorContent, saveMode})
        } catch (e) {
            setValidationError((e as Error).message)
            return
        }

        setSavedContent(editorContent)

        if (saveMode === WebServerConfigSaveMode.WEB_SERVER_CONFIG_SAVE_MODE_VALIDATE) {
            const toast: Toast = {title: "Config is valid", description: selectedFile, level: "Info"} as Toast
            toaster.bake(toast)
            return
        }

        try {
            await reloadWebServer.mutateAsync({name: serviceName})
        } catch (e) {
            openReloadErrorDialog((e as Error).message)
            return
        }

        const toast: Toast = {title: "Config applied", description: selectedFile, level: "Info"} as Toast
        toaster.bake(toast)
    }

    function handleValidate() {
        void saveConfig(WebServerConfigSaveMode.WEB_SERVER_CONFIG_SAVE_MODE_VALIDATE)
    }

    function handleApply() {
        void saveConfig(WebServerConfigSaveMode.WEB_SERVER_CONFIG_SAVE_MODE_APPLY)
    }

    function handleToggleEnabled(entry: WebServerConfigFile) {
        const isEnabled = !(entry.isEnabled ?? false)
        setSiteEnabled.mutateAsync({name: serviceName, fileName: entry.fileName ?? "", isEnabled})
            .then(() => reloadWebServer.mutateAsync({name: serviceName}))
            .then(() => {
                const toast: Toast = {
                    title: isEnabled ? "Site enabled" : "Site disabled",
                    description: entry.fileName,
                    level: "Info",
                } as Toast
                toaster.bake(toast)
            })
            .catch((e: Error) => openReloadErrorDialog(e.message))
    }

    function handleNewSiteNameChange(e: ChangeEvent<HTMLInputElement>) {
        setNewSiteName(e.target.value)
    }

    function handleNewSiteContentChange(e: ChangeEvent<HTMLTextAreaElement>) {
        setNewSiteContent(e.target.value)
    }

    function handleCreateSite() {
        createSite.mutateAsync({name: serviceName, fileName: newSiteName, content: newSiteContent})
            .then(() => {
                setIsNewSiteOpen(false)
                setNewSiteName("")
                setNewSiteContent(NEW_SITE_TEMPLATE)
                const toast: Toast = {title: "Site created (disabled)", description: newSiteName, level: "Info"} as Toast
                toaster.bake(toast)
            })
            .catch(toaster.catchGrpc)
    }

    if (configsQuery.isLoading) {
        return (
            <div className={cls.WebServerConfigsContainer}>
                <SkeletonLoader shape="block" height="10rem"/>
            </div>
        )
    }

    if (configsQuery.isError) {
        return (
            <div className={cls.WebServerConfigsContainer}>
                <QueryErrorState message="Failed to load WebServer configs." onRetry={configsQuery.refetch}/>
            </div>
        )
    }

    const files = configsQuery.data?.files ?? []
    const isDirty = editorContent !== savedContent

    return (
        <div className={cls.WebServerConfigsContainer}>
            <div className={cls.HeaderRow}>
                <span className={cls.Title}>Configs</span>
                <Button sm onClick={() => OpenDialog(<WebServerProxyDialog serviceName={serviceName} environment={environment}/>)} disabled={!environment}>
                    Reverse proxy…
                </Button>
                <Button sm onClick={() => setIsNewSiteOpen((prev) => !prev)}>
                    + New site
                </Button>
            </div>

            {isNewSiteOpen && (
                <div className={cls.NewSiteForm}>
                    <div className={cls.FieldRow}>
                        <label className={cls.FieldLabel}>File name</label>
                        <input
                            className={cls.FieldInput}
                            value={newSiteName}
                            placeholder="my-site.conf"
                            onChange={handleNewSiteNameChange}
                        />
                    </div>
                    <textarea
                        className={cls.Editor}
                        value={newSiteContent}
                        spellCheck={false}
                        onChange={handleNewSiteContentChange}
                    />
                    <div className={cls.ActionsRow}>
                        <Button
                            sm
                            onClick={handleCreateSite}
                            disabled={createSite.isPending || newSiteName === ""}
                        >
                            {createSite.isPending ? "Creating…" : "Create (disabled)"}
                        </Button>
                    </div>
                </div>
            )}

            <CollapsibleListSection title="Config files" items={files} emptyMessage="No config files found."
                searchableText={file => `${file.fileName ?? ""} ${file.isBase ? "base read-only" : file.isEnabled ? "enabled" : "disabled"}`}
                renderList={items => <div className={cls.FileList}>{items}</div>}
                renderItem={file => (
                    <div key={file.fileName} className={cls.FileRow}>
                        <button
                            className={file.fileName === selectedFile ? cls.FileNameActive : cls.FileName}
                            onClick={() => handleSelectFile(file.fileName ?? "")}
                        >
                            {file.fileName}
                        </button>
                        {file.isBase && <span className={cls.Badge}>base · read-only</span>}
                        {!file.isBase && (
                            <Button
                                sm
                                variant="secondary"
                                onClick={() => handleToggleEnabled(file)}
                                disabled={setSiteEnabled.isPending || reloadWebServer.isPending}
                            >
                                {file.isEnabled ? "Disable" : "Enable"}
                            </Button>
                        )}
                    </div>
                )}/>

            {selectedFile !== "" && (
                <div className={cls.EditorSection}>
                    {configQuery.isLoading && <SkeletonLoader shape="block" height="12rem"/>}
                    {configQuery.isError && (
                        <QueryErrorState message="Failed to load config." onRetry={configQuery.refetch}/>
                    )}
                    {configQuery.isSuccess && (
                        <>
                            <textarea
                                className={cls.Editor}
                                value={editorContent}
                                spellCheck={false}
                                readOnly={isBaseSelected}
                                onChange={handleEditorChange}
                            />
                            {validationError !== "" && <pre className={cls.ValidationError}>{validationError}</pre>}
                            {!isBaseSelected && (
                                <div className={cls.ActionsRow}>
                                    <Button
                                        sm
                                        variant="secondary"
                                        onClick={handleValidate}
                                        disabled={putConfig.isPending || reloadWebServer.isPending}
                                    >
                                        Validate
                                    </Button>
                                    <Button
                                        sm
                                        onClick={handleApply}
                                        disabled={!isDirty || putConfig.isPending || reloadWebServer.isPending}
                                    >
                                        {putConfig.isPending || reloadWebServer.isPending ? "Applying…" : "Save & reload"}
                                    </Button>
                                </div>
                            )}
                        </>
                    )}
                </div>
            )}
        </div>
    )
}
