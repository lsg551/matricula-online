package exporter

import "testing"

func Test_structToMap(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		data    any
		tagKey  string
		want    map[string]string
		wantErr bool
	}{
		// TODO: Add test cases.
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, gotErr := structToMap(tt.data, tt.tagKey)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("structToMap() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("structToMap() succeeded unexpectedly")
			}
			// TODO: update the condition below to compare got with tt.want.
			if true {
				t.Errorf("structToMap() = %v, want %v", got, tt.want)
			}
		})
	}
}
