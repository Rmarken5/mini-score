package rest

import (
	"context"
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

func TestRequesterGetScoreboardContextDecodesSiteScoreboardAndPassesContext(t *testing.T) {
	type ctxKey string
	const key ctxKey = "test-key"
	ctx := context.WithValue(context.Background(), key, "present")

	payload := `{
		"events": [{
			"id": "401873156",
			"uid": "s:20~l:28~e:401873156",
			"date": "2027-01-01T01:15Z",
			"status": {
				"period": 2,
				"displayClock": "08:30",
				"clock": 510.0,
				"type": {"name":"STATUS_IN_PROGRESS","state":"in","completed":false,"description":"In Progress","detail":"2nd","shortDetail":"2nd"}
			},
			"competitions": [{
				"competitors": [
					{"homeAway":"home","score":"7","winner":false,"team":{"abbreviation":"CIN"}},
					{"homeAway":"away","score":"14","winner":true,"team":{"abbreviation":"BAL"}}
				]
			}]
		}]
	}`

	var sawContextValue any
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		sawContextValue = r.Context().Value(key)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
	req := NewRequester(zerolog.Nop(), client)

	got, err := req.GetScoreboardContext(ctx)
	require.NoError(t, err)
	assert.Equal(t, "present", sawContextValue)
	require.Len(t, got.Events, 1)
	event := got.Events[0]
	assert.Equal(t, "401873156", event.ID)
	assert.Equal(t, 2, event.Status.Period)
	assert.Equal(t, "08:30", event.Status.DisplayClock)
	require.Len(t, event.Competitions[0].Competitors, 2)
	assert.Equal(t, "CIN", event.Competitions[0].Competitors[0].Team.Abbreviation)
	assert.Equal(t, "14", event.Competitions[0].Competitors[1].Score)
	assert.Len(t, got.AllEvents(), 1)
}

func TestRequesterGetGameSummary(t *testing.T) {
	payload := `{"header":{"competitions":[{"competitors":[
		{"homeAway":"home","score":"21","team":{"abbreviation":"KC"},"linescores":[{"displayValue":"7"},{"displayValue":"7"},{"displayValue":"7"},{"displayValue":"0"}]},
		{"homeAway":"away","score":"14","team":{"abbreviation":"BAL"},"linescores":[{"displayValue":"7"},{"displayValue":"7"},{"displayValue":"0"},{"displayValue":"0"}]}
	]}]}}`
	req, body := newTestRequester(&http.Response{StatusCode: http.StatusOK, Status: payload}, nil)

	got, err := req.GetGameSummary(context.Background(), "g1")
	require.NoError(t, err)
	require.Len(t, got.Header.Competitions, 1)
	require.Len(t, got.Header.Competitions[0].Competitors, 2)
	assert.Equal(t, "KC", got.Header.Competitions[0].Competitors[0].Team.Abbreviation)
	assert.Equal(t, "7", got.Header.Competitions[0].Competitors[0].Linescores[0].DisplayValue)
	require.NotNil(t, body())
	assert.True(t, body().closed)
}

func TestRequesterGetGameSummaryRequiresEventID(t *testing.T) {
	req, _ := newTestRequester(&http.Response{StatusCode: http.StatusOK, Status: `{}`}, nil)
	_, err := req.GetGameSummary(context.Background(), "")
	require.Error(t, err)
}

func TestRequesterGetScoreboardContextPropagatesCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, r.Context().Err()
	})}
	req := NewRequester(zerolog.Nop(), client)
	_, err := req.GetScoreboardContext(ctx)
	require.ErrorIs(t, err, context.Canceled)
}
