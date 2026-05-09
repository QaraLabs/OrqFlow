package database

import "encoding/json"

func encode(value any) []byte {
	if value == nil {
		return []byte("{}")
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return []byte("{}")
	}
	return payload
}

func encodeNullable(value any) []byte {
	if value == nil {
		return []byte("null")
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return []byte("null")
	}
	return payload
}
