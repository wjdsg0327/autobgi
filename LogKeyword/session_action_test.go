package LogKeyword

import "testing"

func TestValidateSessionActionData(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		wantErr bool
	}{
		{name: "valid", data: `{"profileId":"profile-1","actionId":"action-1"}`},
		{name: "empty", data: "", wantErr: true},
		{name: "missing action", data: `{"profileId":"profile-1"}`, wantErr: true},
		{name: "unknown field", data: `{"profileId":"profile-1","actionId":"action-1","extra":true}`, wantErr: true},
		{name: "trailing value", data: `{"profileId":"profile-1","actionId":"action-1"} []`, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := validateSessionActionData(test.data); (err != nil) != test.wantErr {
				t.Fatalf("validateSessionActionData() error = %v, wantErr=%t", err, test.wantErr)
			}
		})
	}
}
