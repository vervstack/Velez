import {useState} from "react"
import {useQuery} from "@tanstack/react-query"
import {ConfirmDialog} from "@vervstack/chures"

import cls from "@/pages/service/widgets/DindSections.module.css"
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx"
import {useToaster} from "@/app/hooks/toaster/Toaster.ts"
import Button from "@/components/base/Button.tsx"
import CopyIcon from "@/components/base/icons/CopyIcon.tsx"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import IssueDindCertificateDialog from "@/dialogs/IssueDindCertificateDialog/IssueDindCertificateDialog.tsx"
import {dindsService} from "@/processes/api/dinds.ts"
import {copyText} from "@/processes/clipboard.ts"
import {buildDockerHostLine, downloadDindBundle} from "@/processes/dindBundleDownload.ts"
import {IssueDindCertificateMutation, useDindCertificateQuery} from "@/processes/queries/dinds.ts"

interface Props { name: string; environment?: string }

function CopyButton({value, disabled, label = "Copy"}: { value: string; disabled?: boolean; label?: string }) {
    const [copied, setCopied] = useState(false)
    const toaster = useToaster()
    async function copy() {
        const ok = await copyText(value)
        if (!ok) {
            toaster.bake({title: "Copy failed", description: "Clipboard unavailable.", level: "Error"})
            return
        }
        setCopied(true)
        setTimeout(() => setCopied(false), 1500)
    }
    return <Button variant="secondary" size="action" disabled={disabled || !value}
        leftIcon={<CopyIcon className={cls.CopyIcon}/>} onClick={() => void copy()}>
        {copied ? "Copied" : label}</Button>
}

export default function DindCertificateSection({name, environment}: Props) {
    const query = useDindCertificateQuery(name, environment)
    const issue = IssueDindCertificateMutation()
    const {OpenDialog, CloseDialog} = useDialog()
    const toaster = useToaster()
    const cert = query.data
    const bundleQuery = useQuery({
        queryKey: ["dinds", "client-bundle", name, environment ?? ""],
        queryFn: () => dindsService.getDindClientBundle({name, environment}),
        enabled: Boolean(cert?.hasCertificate),
    })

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

    const host = window.location.hostname
    const port = cert?.socketHostPort || 2375
    const endpoint = `${host}:${port}`
    const dockerHostUrl = `tcp://${endpoint}`
    const envLine = buildDockerHostLine(host, cert?.socketHostPort)
    const bundle = bundleQuery.data
    const pems = [
        {label: "CA certificate (ca.pem)", value: bundle?.caPem || cert?.caPem || ""},
        {label: "Client certificate (cert.pem)", value: bundle?.certPem || ""},
        {label: "Client private key (key.pem)", value: bundle?.keyPem || ""},
    ]

    return (
        <section className={cls.Card}>
            <h2 className={cls.Title}>Certificate</h2>
            {!cert?.hasCertificate ? <>
                <p className={cls.Text}>No mTLS certificate issued for this daemon. Issue one to connect securely.</p>
                <div className={cls.Actions}><Button onClick={openIssue}>Issue certificate</Button></div>
            </> : <>
                <div className={cls.MetaGrid}>
                    <div className={cls.MetaItem}>
                        <span className={cls.MetaLabel}>Mode</span>
                        <span className={cls.Text}>{cert.socketExposed ? "mTLS exposed" : "mTLS (socket private)"}</span>
                    </div>
                    <div className={cls.MetaItem}>
                        <span className={cls.MetaLabel}>Expires</span>
                        <span className={cls.Text}>{cert.expiresAt ? new Date(cert.expiresAt as never).toLocaleString() : "-"}</span>
                    </div>
                    <div className={cls.MetaItem}>
                        <span className={cls.MetaLabel}>CA fingerprint</span>
                        <code className={cls.Mono}>{cert.caFingerprint || "-"}</code>
                    </div>
                </div>

                <div className={cls.Panel}>
                    <div className={cls.Row}>
                        <span className={cls.MetaLabel}>IP + port</span>
                        <code className={cls.Code}>{endpoint}</code>
                        <CopyButton value={endpoint}/>
                    </div>
                    <div className={cls.Row}>
                        <span className={cls.MetaLabel}>DOCKER_HOST</span>
                        <code className={cls.Code}>{dockerHostUrl}</code>
                        <CopyButton value={dockerHostUrl}/>
                    </div>
                    <div className={cls.Row}>
                        <span className={cls.MetaLabel}>Env snippet</span>
                        <code className={cls.Code}>{envLine}</code>
                        <CopyButton value={envLine}/>
                    </div>
                    <p className={cls.Text}>Set DOCKER_CERT_PATH to the folder containing the three PEM files.</p>
                </div>

                <div className={cls.CertSection}>
                    <div className={cls.SectionBar}>
                        <h3 className={cls.SubTitle}>Client certificates</h3>
                        <CopyButton label="Copy all" value={pems.map(item => item.value).filter(Boolean).join("\n")}
                            disabled={!bundle?.caPem && !cert.caPem}/>
                    </div>
                    {bundleQuery.isLoading ? <SkeletonLoader shape="block" width="100%" height="10rem"/> :
                        <div className={cls.PemList}>
                            {pems.map(item => <div key={item.label} className={cls.PemItem}>
                                <span className={cls.MetaLabel}>{item.label}</span>
                                <div className={cls.PemWrap}>
                                    <pre className={cls.PemBlock}>{item.value || "Unavailable"}</pre>
                                    <div className={cls.PemCopy}><CopyButton value={item.value}/></div>
                                </div>
                            </div>)}
                        </div>}
                </div>

                <div className={cls.Actions}>
                    <Button variant="primary" onClick={() => void downloadDindBundle(name, environment, cert.socketHostPort)
                        .catch(toaster.catchGrpc)}>Download client bundle</Button>
                    <Button onClick={openRotate}>Rotate certificates</Button>
                    {!cert.socketExposed && <Button onClick={openIssue}>Expose socket with mTLS</Button>}
                </div>
            </>}
        </section>
    )
}
