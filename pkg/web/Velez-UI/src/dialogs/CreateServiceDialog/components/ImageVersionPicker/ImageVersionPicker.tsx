import cls from "@/dialogs/CreateServiceDialog/components/ImageVersionPicker/ImageVersionPicker.module.css"
import Input from "@/components/base/Input.tsx"

interface Props {
    image: string
    tag: string
    onImageChange(image: string): void
    onTagChange(tag: string): void
}

export default function ImageVersionPicker({image, tag, onImageChange, onTagChange}: Props) {
    return (
        <div className={cls.ImageVersionPickerContainer}>
            <div className={cls.Row}>
                <Input label="Image" inputValue={image} onChange={onImageChange}
                       error={!image.trim() ? "Image is required" : undefined}/>
                <Input label="Version" inputValue={tag} onChange={onTagChange} placeholder="latest"/>
            </div>
        </div>
    )
}
