package payment

import (
	"net/http"
	"net/http/httptest"
)

// fakeGateway: SSLCommerz er jaygay handler; network ba base URL override nai, tai asol host o r.URL e dekha jay.
// Shape amader dhore newa (M10: jachai baki), asol gateway er proman na.
type fakeGateway http.HandlerFunc

func (f fakeGateway) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	f(w, r)
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	return w.Result(), nil
}

func fakeClient(h http.HandlerFunc) *Client {
	c := NewClient("https://api.example.test")
	c.HTTP.Transport = fakeGateway(h)
	return c
}
