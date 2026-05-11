package worker

import (
	"fmt"
	"net/http"
	"strings"
)

type HTTPDelivery struct{}

func (d *HTTPDelivery) Deliver(url string, payload string) error {
	resp, err := http.Post(url, "application/json", strings.NewReader(payload))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("delivery failed with status %d", resp.StatusCode)
	}

	return nil
}