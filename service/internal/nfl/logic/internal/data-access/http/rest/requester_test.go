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

func TestRequesterGetScoreboardForDateContext(t *testing.T) {
	payload := `{
		"events": [{
			"id": "401873026",
			"date": "2026-11-01T18:00Z",
			"status": {"type": {"name":"STATUS_FINAL","state":"post","completed":true}},
			"competitions": [{
				"competitors": [
					{"homeAway":"home","score":"10","team":{"abbreviation":"BAL"},"linescores":[
						{"displayValue":"7","value":7.0,"period":1},
						{"displayValue":"0","value":0.0,"period":2}
					]},
					{"homeAway":"away","score":"36","team":{"abbreviation":"BUF"},"linescores":[
						{"displayValue":"10","value":10.0,"period":1}
					]}
				]
			}]
		}]
	}`

	var gotURL string
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotURL = r.URL.String()
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
	req := NewRequester(zerolog.Nop(), client)

	got, err := req.GetScoreboardForDateContext(context.Background(), "20261101")
	require.NoError(t, err)
	assert.Equal(t, scoreboardURL+"?dates=20261101", gotURL)
	require.Len(t, got.Events, 1)
	event := got.Events[0]
	assert.Equal(t, "401873026", event.ID)
	require.Len(t, event.Competitions[0].Competitors, 2)
	home := event.Competitions[0].Competitors[0]
	require.Len(t, home.Linescores, 2)
	assert.Equal(t, "7", home.Linescores[0].DisplayValue)
	assert.Equal(t, 7.0, home.Linescores[0].Value)
	assert.Equal(t, 1, home.Linescores[0].Period)
}

func TestRequesterGetScoreboardForDateContextRequiresDate(t *testing.T) {
	req, _ := newTestRequester(&http.Response{StatusCode: http.StatusOK, Status: `{}`}, nil)
	_, err := req.GetScoreboardForDateContext(context.Background(), "   ")
	require.Error(t, err)
}

func TestRequesterGetScoreboardForDateContextPropagatesCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, r.Context().Err()
	})}
	req := NewRequester(zerolog.Nop(), client)
	_, err := req.GetScoreboardForDateContext(ctx, "20261101")
	require.ErrorIs(t, err, context.Canceled)
}
