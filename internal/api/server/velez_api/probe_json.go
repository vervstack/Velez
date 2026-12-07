package velez_api

import (
	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/encoding/protojson"
)

func (p *Probe) MarshalJSON() ([]byte, error) {
	data, err := protojson.Marshal(p)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return data, nil
}

func (p *Probe) UnmarshalJSON(data []byte) error {
	err := protojson.Unmarshal(data, p)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}
