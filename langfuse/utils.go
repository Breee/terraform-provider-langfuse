package langfuse

import (
	"context"
	"errors"
	"fmt"
	"net/http"
)

// ErrUnauthorized marks a 401 response: the credentials are invalid, for example a deleted API key.
var ErrUnauthorized = errors.New("unauthorized")

// apiResponse is implemented by every generated *Response type.
type apiResponse interface {
	StatusCode() int
	GetBody() []byte
}

// payload returns the decoded success body, or an error carrying the status and raw body of any other response.
func payload[T any](resp apiResponse, value *T) (*T, error) {
	if value == nil {
		return nil, &statusError{
			status:  resp.StatusCode(),
			message: fmt.Sprintf("request failed with status code %d, response body: %s", resp.StatusCode(), string(resp.GetBody())),
		}
	}
	return value, nil
}

type statusError struct {
	status  int
	message string
}

func (e *statusError) Error() string { return e.message }

func (e *statusError) Is(target error) bool {
	return target == ErrUnauthorized && e.status == http.StatusUnauthorized
}

func basicAuth(publicKey, privateKey string) func(context.Context, *http.Request) error {
	return func(_ context.Context, req *http.Request) error {
		req.SetBasicAuth(publicKey, privateKey)
		return nil
	}
}

func bearerAuth(token string) func(context.Context, *http.Request) error {
	return func(_ context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Bearer "+token)
		return nil
	}
}

func stringMap(m map[string]any) (map[string]string, error) {
	if m == nil {
		return nil, nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("metadata value for key %q is %T, expected string", k, v)
		}
		out[k] = s
	}
	return out, nil
}

// anyMapPtr keeps the previous omitempty behaviour: nil and empty maps are not sent.
func anyMapPtr(m map[string]string) *map[string]any {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return &out
}
