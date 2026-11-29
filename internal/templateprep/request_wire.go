package templateprep

import "encoding/json"

// MarshalJSON preserves explicit [] as selection replacement while nil omits it.
func (r TemplateInventoryRequest) MarshalJSON() ([]byte, error) {
	type plain TemplateInventoryRequest
	data, err := json.Marshal(plain(r))
	if err != nil || r.SourceHandles == nil {
		return data, err
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	fields["sourceHandles"], err = json.Marshal(r.SourceHandles)
	if err != nil {
		return nil, err
	}
	return json.Marshal(fields)
}
