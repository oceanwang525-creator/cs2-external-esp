//go:build !windows && !darwin

package mousectl

func newPlatformBackend(_ Options) (platformBackend, error) {
	return nil, ErrUnsupportedPlatform
}
