import {useState} from "react";

import {validateServiceName} from "@/processes/mappings/instanceName.ts"
import {CreateServiceRequest} from "@/app/api/velez";
import Button from "@/components/base/Button.tsx";
import Input from "@/components/base/Input.tsx";

interface InitServiceWidgetProps {
    createCallback: (req: CreateServiceRequest) => Promise<void>;
}

export default function InitServiceWidget({createCallback}: InitServiceWidgetProps) {
    const [isActive, setIsActive] = useState<boolean>(true);

    // TODO - when user inputs service name - check that this name is not already exists
    const [serviceName, setServiceName] = useState<string>('');
    const [isNameTouched, setIsNameTouched] = useState(false);


    const nameError = validateServiceName(serviceName)

    function callCreateCallback() {
        if (!serviceName || nameError) return
        setIsActive(false);
        const req: CreateServiceRequest = {
            name: serviceName
        }

        createCallback(req)
            .finally(() => setIsActive(true))
    }

    return (
        <div>
            <Input
                label={'Service Name'}
                inputValue={serviceName} onChange={setServiceName} onLeave={() => setIsNameTouched(true)}
                error={nameError || (isNameTouched && !serviceName ? "Name is required" : undefined)}/>

            <Button
                isDisabled={!isActive || !serviceName || Boolean(nameError)}
                onClick={callCreateCallback}
                title={"Create"}/>
        </div>
    )
}
