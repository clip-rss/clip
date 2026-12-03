//go:build !windows

package nativeactivation

import "context"

type Broker struct{ Clicks chan int64 }

func Open(_ context.Context, root, rawURL string) (*Broker, bool, error) {
	b := &Broker{Clicks: make(chan int64, 1)}
	if rawURL != "" {
		id, err := ForProfile(root).Parse(rawURL)
		if err != nil {
			return nil, false, err
		}
		b.Clicks <- id
	}
	return b, false, nil
}
func (*Broker) Close() {}
