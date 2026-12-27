import {ConfirmDialog} from "@vervstack/chures"

import cls from "@/pages/service/widgets/DindSections.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import IssueDindCertificateDialog from "@/dialogs/IssueDindCertificateDialog/IssueDindCertificateDialog.tsx"
import {buildDockerHostLine, downloadDindBundle} from "@/processes/dindBundleDownload.ts"
import {IssueDindCertificateMutation, useDindCertificateQuery} from "@/processes/queries/dinds.ts"

interface Props { name: string; environment?: string }

export default function DindCertificateSection({name, environment}: Props) {
    const query = useDindCertificateQuery(name, environment)
    const issue = IssueDindCertificateMutation()
    const {OpenDialog, CloseDialog} = useDialog()
    const toaster = useToaster()
    const cert = query.data

    function openIssue() {
        OpenDialog(<IssueDindCertificateDialog name={name} environment={environment} initialExposeSocket/>)
    }
    function openRotate() {
        async function rotate() {
            try {
                await issue.mutateAsync({name, environment, enableSocketExposure: Boolean(cert?.socketExposed),
                    socketHostPort: cert?.socketExposed ? cert.socketHostPort : undefined})
                CloseDialog()
                toaster.bake({title: "Certificate rotation queued", description: name, level: "Info"})
            } catch (error) { toaster.catchGrpc(error instanceof Error ? error : new Error(String(error))) }
        }
        OpenDialog(<ConfirmDialog title="Rotate certificates?" confirmLabel="Rotate certificates"
            message="New certificates replace the old ones. Re-download the client bundle. The outer DinD recreates."
            onConfirm={rotate} onClose={CloseDialog}/>)
    }
    if (query.isLoading) return <SkeletonLoader shape="block" width="100%" height="8rem"/>
    if (query.isError) return <QueryErrorState onRetry={() => void query.refetch()}/>
    return (
        <section className={cls.Card}>
            <h2 className={cls.Title}>Certificate</h2>
            {!cert?.hasCertificate ? <>
                <p>No mTLS certificate issued for this daemon. Issue one to connect securely.</p>
                <div className={cls.Actions}><Button onClick={openIssue}>Issue certificate</Button></div>
            </> : <>
                <p>{cert.socketExposed ? `mTLS enabled on host port ${cert.socketHostPort}` :
                    "mTLS certificates issued · socket exposure disabled"}</p>
                {cert.expiresAt && <p>Expires: {new Date(cert.expiresAt as never).toLocaleString()}</p>}
                <p className={cls.Wrap}>CA fingerprint: <code>{cert.caFingerprint || "-"}</code></p>
                <code className={cls.Wrap}>{buildDockerHostLine(window.location.hostname, cert.socketHostPort)}</code>
                <p>Set DOCKER_CERT_PATH to the folder containing the three PEM files.</p>
                <div className={cls.Actions}>
                    <Button onClick={() => void downloadDindBundle(name, environment, cert.socketHostPort)
                        .catch(toaster.catchGrpc)}>Download client bundle</Button>
                    <Button onClick={openRotate}>Rotate certificates</Button>
                    {!cert.socketExposed && <Button onClick={openIssue}>Expose socket with mTLS</Button>}
                </div>
            </>}
        </section>
    )
}
