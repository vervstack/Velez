import {useState} from 'react';

import cls from '@/dialogs/SelfRedeployDialog/SelfRedeployDialog.module.css';

import {useToaster} from '@/app/hooks/toaster/Toaster.ts';
import {useDialog} from '@/app/hooks/dialog/Dialog.tsx';
import {SelfRedeployMutation} from '@/processes/queries/control_plane.ts';
import Button from '@/components/base/Button.tsx';
import ImageTagPicker, {imageRepositoryOf} from '@/components/ImageTagPicker/ImageTagPicker';

export const DEFAULT_VELEZ_IMAGE = 'vervstack/velez';
export const DEFAULT_VELEZ_TAG = 'latest';

export default function SelfRedeployDialog() {
    const [image, setImage] = useState(DEFAULT_VELEZ_IMAGE);
    const [tag, setTag] = useState(DEFAULT_VELEZ_TAG);

    const toaster = useToaster();
    const {CloseDialog} = useDialog();

    const selfRedeploy = SelfRedeployMutation();

    function handleImageChange(next: string) {
        setImage(next);
        setTag('');
    }

    function handleRedeploy() {
        const repo = imageRepositoryOf(image);
        const fullImage = tag.trim() ? `${repo}:${tag.trim()}` : repo;

        selfRedeploy.mutateAsync(fullImage)
            .then((response) => {
                if (response.accepted) {
                    toaster.bake({
                        title: 'Redeploy started',
                        description: 'Velez is redeploying itself. Track progress and errors in the velez-swapper container logs.',
                        level: 'Info',
                    });
                }
                CloseDialog();
            })
            .catch(toaster.catchGrpc);
    }

    return (
        <div className={cls.ModalContainer}>
            <div className={cls.ModalHeader}>
                <h2 className={cls.ModalTitle}>Redeploy Velez</h2>
            </div>

            <div className={cls.ModalContent}>
                <p className={cls.ConfirmText}>
                    Default image is {DEFAULT_VELEZ_IMAGE}. Pick a version for it or type your own image
                    to choose one of its published tags. Velez pulls the selected image and replaces its own container.
                </p>

                <div className={cls.FieldsWrapper}>
                    <ImageTagPicker
                        image={image}
                        tag={tag}
                        onImageChange={handleImageChange}
                        onTagChange={setTag}
                        disabled={selfRedeploy.isPending}
                    />
                </div>

                <div className={cls.ActionsRow}>
                    <Button variant="secondary" onClick={CloseDialog} disabled={selfRedeploy.isPending}>
                        Cancel
                    </Button>
                    <Button
                        variant="primary"
                        onClick={handleRedeploy}
                        disabled={selfRedeploy.isPending || !image.trim()}
                    >
                        {selfRedeploy.isPending ? 'Redeploying…' : 'Redeploy'}
                    </Button>
                </div>
            </div>
        </div>
    );
}
