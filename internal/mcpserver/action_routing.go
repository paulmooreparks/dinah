package mcpserver

import (
	"encoding/json"
	"errors"
)

func checkActionFields(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	_, actions := fields["actionRecipients"]
	_, mentions := fields["mentions"]
	if actions && mentions {
		return errors.New("provide actionRecipients or mentions, not both")
	}
	return nil
}

func (in *sendIn) UnmarshalJSON(data []byte) error {
	if err := checkActionFields(data); err != nil {
		return err
	}
	type wire sendIn
	return json.Unmarshal(data, (*wire)(in))
}

func (in *replyIn) UnmarshalJSON(data []byte) error {
	if err := checkActionFields(data); err != nil {
		return err
	}
	type wire replyIn
	return json.Unmarshal(data, (*wire)(in))
}
