package rest

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type trackingBody struct {
	io.Reader
	closed bool
}

func (b *trackingBody) Close() error {
	b.closed = true
	return nil
}

func newTestRequester(resp *http.Response, err error) (*RequesterImpl, func() *trackingBody) {
	var body *trackingBody
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		if err != nil {
			return nil, err
		}
		body = &trackingBody{Reader: strings.NewReader(resp.Status)}
		resp.Body = body
		return resp, nil
	})}
	return NewRequester(zerolog.Nop(), client), func() *trackingBody { return body }
}

func TestRequesterGetScoreboardClosesBodyOnNon200(t *testing.T) {
	req, body := newTestRequester(&http.Response{StatusCode: http.StatusInternalServerError, Status: "boom"}, nil)

	_, err := req.GetScoreboard()
	require.Error(t, err)
	require.NotNil(t, body())
	assert.True(t, body().closed, "response body must be closed on non-200 responses")
}

func TestRequesterGetScoreboardClosesBodyOnDecodeError(t *testing.T) {
	req, body := newTestRequester(&http.Response{StatusCode: http.StatusOK, Status: "not-json"}, nil)

	_, err := req.GetScoreboard()
	require.Error(t, err)
	require.NotNil(t, body())
	assert.True(t, body().closed, "response body must be closed on decode errors")
}

func TestRequesterGetScoreboardSuccess(t *testing.T) {
	payload := `{"content":{"sbData":{"events":[{"uid":"espn:123"}]}}}`
	req, body := newTestRequester(&http.Response{StatusCode: http.StatusOK, Status: payload}, nil)

	got, err := req.GetScoreboard()
	require.NoError(t, err)
	assert.Equal(t, "espn:123", got.Content.SBData.Events[0].UID)
	require.NotNil(t, body())
	assert.True(t, body().closed, "response body must be closed on success")
}

func TestRequesterGetScoreboardRequestError(t *testing.T) {
	req, _ := newTestRequester(nil, errors.New("network down"))

	_, err := req.GetScoreboard()
	require.Error(t, err)
}
