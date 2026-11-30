package form

import "testing"

func TestSuccessResponse(t *testing.T) {
	got := SuccessResponse("done")
	want := Success{Status: 200, Message: "done"}
	if got != want {
		t.Errorf("SuccessResponse() = %+v, want %+v", got, want)
	}
}
