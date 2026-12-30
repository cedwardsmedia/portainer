package containers

import (
	"errors"
	"net/http"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/dataservices"
	"github.com/portainer/portainer/api/docker/imagestatus"
	"github.com/portainer/portainer/api/http/middlewares"
	"github.com/portainer/portainer/api/http/security"
	"github.com/portainer/portainer/api/internal/registryutils/access"
	"github.com/portainer/portainer/api/logs"
	httperror "github.com/portainer/portainer/pkg/libhttp/error"
	"github.com/portainer/portainer/pkg/libhttp/request"
	"github.com/portainer/portainer/pkg/libhttp/response"
)

// @id dockerContainerImageStatus
// @summary Check whether a newer image is available for a container
// @description Compares the image used by the container with the one in its registry. Registry results are cached for up to an hour.
// @description **Access policy**: authenticated user with access to the environment and to the container through its resource control
// @tags docker
// @security ApiKeyAuth
// @security jwt
// @produce json
// @param environmentId path int true "Environment identifier"
// @param containerId path string true "Container identifier (full ID, short ID or name)"
// @success 200 {object} imagestatus.Result "Success"
// @failure 400 "Invalid request, or image checks are disabled for the environment"
// @failure 403 "Permission denied to access the container"
// @failure 404 "Environment or container not found"
// @failure 500 "Internal server error"
// @router /docker/{environmentId}/containers/{containerId}/image_status [get]
func (handler *Handler) containerImageStatus(w http.ResponseWriter, r *http.Request) *httperror.HandlerError {
	containerRef, err := request.RetrieveRouteVariableValue(r, "containerId")
	if err != nil {
		return httperror.BadRequest("Invalid container identifier route variable", err)
	}

	endpoint, err := middlewares.FetchEndpoint(r)
	if err != nil {
		return httperror.NotFound("Unable to find an environment on request context", err)
	}

	if !endpoint.EnableImageNotification {
		return httperror.BadRequest("Image update checks are disabled for this environment", errors.New("image update checks are disabled"))
	}

	agentTargetHeader := r.Header.Get(portainer.PortainerAgentTargetHeader)

	container, accessErr := handler.inspectAuthorizedContainer(r, endpoint, containerRef, agentTargetHeader, "Permission denied to access the container")
	if accessErr != nil {
		return accessErr
	}

	securityContext, err := security.RetrieveRestrictedRequestContext(r)
	if err != nil {
		return httperror.InternalServerError("Unable to retrieve user details from request context", err)
	}

	var registries []portainer.Registry
	if err := handler.dataStore.ViewTx(func(tx dataservices.DataStoreTx) error {
		var err error
		registries, err = access.AccessibleRegistries(tx, securityContext, endpoint.ID)

		return err
	}); err != nil {
		return httperror.InternalServerError("Unable to retrieve registries from the database", err)
	}

	cli, err := handler.dockerClientFactory.CreateClient(endpoint, agentTargetHeader, nil)
	if err != nil {
		return httperror.InternalServerError("Unable to connect to the Docker daemon", err)
	}
	defer logs.CloseAndLogErr(cli)

	return response.JSON(w, imagestatus.NewChecker(handler.dataStore, registries).Container(r.Context(), cli, container))
}
