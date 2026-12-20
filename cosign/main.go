// Cosign container image signing in a Dagger module
package main

import (
	"context"
	"dagger/cosign/internal/dagger"
	"strings"
)

// Cosign represents the cosign Dagger module type
type Cosign struct{}

// Sign will run cosign from the image, as defined by the cosignImage
// parameter, to sign the given Container image digests
//
// Note: keyless signing not supported as-is
//
// See https://edu.chainguard.dev/open-source/sigstore/cosign/an-introduction-to-cosign/
func (f *Cosign) Sign(
	ctx context.Context,
	// Cosign private key
	privateKey dagger.Secret,
	// Cosign password
	password dagger.Secret,
	// registry username
	//+optional
	registryUsername *string,
	// registry password
	//+optional
	registryPassword *dagger.Secret,
	// Docker config
	//+optional
	dockerConfig *dagger.File,
	// Cosign container image
	//+optional
	//+default="ghcr.io/sigstore/cosign/cosign:v3.1.7@sha256:14c59b6bf8c81a92558aef3628978860e0ca4997797cff8d1bb363d61266134d"
	cosignImage *string,
	// Cosign container image user
	//+optional
	//+default="nonroot"
	cosignUser *string,
	// Publish a .sig attachment for containers/image sigstoreSigned policies instead of an OCI bundle.
	//+optional
	sigstoreAttachment bool,
	// Container image digests to sign
	digests ...string,
) ([]string, error) {
	cosign := dag.Container().
		From(*cosignImage).
		WithUser(*cosignUser).
		WithEnvVariable("COSIGN_YES", "true").
		WithSecretVariable("COSIGN_PASSWORD", &password).
		WithSecretVariable("COSIGN_PRIVATE_KEY", &privateKey)
	if dockerConfig != nil {
		cosign = cosign.WithMountedFile(
			"/home/nonroot/.docker/config.json",
			dockerConfig,
			dagger.ContainerWithMountedFileOpts{Owner: *cosignUser})
	}

	stdouts := []string{}
	signed := make(map[string]string)
	for _, d := range digests {
		// Dagger can publish several tags of the same repository@digest.
		if name, digest, ok := strings.Cut(d, "@"); ok {
			if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
				d = name[:i] + "@" + digest
			}
		}
		if stdout, ok := signed[d]; ok {
			stdouts = append(stdouts, stdout)
			continue
		}
		cmd := []string{"cosign", "sign", d, "--key", "env://COSIGN_PRIVATE_KEY"}
		if sigstoreAttachment {
			// Cosign 3's default signing config requires the new bundle format.
			cmd = append(cmd, "--use-signing-config=false", "--new-bundle-format=false", "--registry-referrers-mode=legacy")
		}
		if registryUsername != nil && registryPassword != nil {
			pwd, err := registryPassword.Plaintext(ctx)
			if err != nil {
				return nil, err
			}

			cmd = append(
				cmd,
				"--registry-username",
				*registryUsername,
				"--registry-password",
				pwd,
			)
		}
		stdout, err := cosign.WithExec(cmd).Stdout(ctx)
		if err != nil {
			return nil, err
		}

		signed[d] = stdout
		stdouts = append(stdouts, stdout)
	}

	return stdouts, nil
}
