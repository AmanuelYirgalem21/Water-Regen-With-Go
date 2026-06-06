package main

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/waterregen/backend/internal/store"
)

// CreateTankRequest represents the incoming JSON schema context
type CreateTankRequest struct {
	TankName                     string             `json:"tankName" validate:"required,max=100"`
	Strain                       store.ShrimpStrain `json:"strain" validate:"required,oneof=sis-1 sis-2 sis-3 sis-4"`
	AvgBodyWeightAtStockingGrams float64            `json:"avgBodyWeightAtStockingGrams" validate:"required,gt=0"`
	NumberStockedPcs             int32              `json:"numberStockedPcs" validate:"required,gte=0"`
	SalinityPercentage           *float64           `json:"salinityPercentage,omitempty" validate:"omitempty,gte=0,lte=100"`

	// Optional initial metrics nested payload configuration
	InitialHusbandryData *InitialHusbandryDataRequest `json:"initialMetrics,omitempty" validate:"omitempty"`
}

type InitialHusbandryDataRequest struct {
	WaterTemperatureCelsius *float64 `json:"waterTemperatureCelsius,omitempty" validate:"omitempty"`
	DissolvedOxygenMgPerL   *float64 `json:"dissolvedOxygenMgPerL,omitempty" validate:"omitempty,gte=0"`
	PhValue                 *float64 `json:"phValue,omitempty" validate:"omitempty"`
	Nh4AmmoniaMgPerL        *float64 `json:"nh4AmmoniaMgPerL,omitempty" validate:"omitempty,gte=0"`
	No2NitriteMgPerL        *float64 `json:"no2NitriteMgPerL,omitempty" validate:"omitempty,gte=0"`
	AlkalinityMgPerL        *float64 `json:"alkalinityMgPerL,omitempty" validate:"omitempty,gte=0"`
}

// CreateTankResponse outlines what is returned to the frontend mobile client
type CreateTankResponse struct {
	Tank           store.Tank                      `json:"tank"`
	InitialMetrics *store.TankInitialHusbandryData `json:"initialMetrics,omitempty"`
}

type UpdateTankRequest struct {
	TankName           *string             `json:"tankName,omitempty" validate:"omitempty,max=100"`
	Strain             *store.ShrimpStrain `json:"strain,omitempty" validate:"omitempty,oneof=sis-1 sis-2 sis-3 sis-4"`
	SalinityPercentage *float64            `json:"salinityPercentage,omitempty" validate:"omitempty,gte=0"`
}

// GetAquacultureOverviewRequest handles analytics parameters configurations
type GetAquacultureOverviewRequest struct {
	RangeStart  time.Time `json:"rangeStart" validate:"required,pastorpresent"`
	RangeEnd    time.Time `json:"rangeEnd" validate:"required,pastorpresent"`
	HourlyView  bool      `json:"hourlyView"`
	FeedingInfo bool      `json:"feedingInfo"`
}

// createTankHandler Instantiates a fresh tank tracking asset entry
//
//	@Summary		Provision a new shrimp farming tank
//	@Description	Registers a physical pond tracking asset bounded to the authenticated operator's account context, optionally initializing historical baseline logs for startup husbandry metrics inside a single transaction.
//	@Tags			Tanks
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		CreateTankRequest									true	"JSON lifecycle body parameters for initializing structural layout data elements"
//	@Success		201		{object}	EnvelopeSuccessResponse{data=CreateTankResponse}	"Tank tracking asset and conditional log metrics provisioned successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse								"Malformed inbound payload, structural value schema evaluation constraints, or pointer mapping breach"
//	@Failure		401		{object}	EnvelopeErrorResponse								"Missing, invalid, or expired session signature authorization headers"
//	@Failure		500		{object}	EnvelopeErrorResponse								"Internal runtime exceptions, storage query pipeline timeouts, or transaction execution failure"
//	@Router			/v1/tanks [post]
func (app *application) createTankHandler(w http.ResponseWriter, r *http.Request) {
	user := app.getUserFromContext(r)

	var payload CreateTankRequest
	if err := readJSON(w, r, &payload); err != nil {
		wrappedErr := fmt.Errorf("failed parsing/reading inbound request JSON payload: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	if err := Validate.Struct(payload); err != nil {
		wrappedErr := fmt.Errorf("inbound payload failed structural schema validation constraints: %w", err)
		app.badRequestResponse(w, r, wrappedErr)
		return
	}

	// 1. Initialize the new aggregated store composition wrapper model
	var tankCreation store.TankAtCreation

	// 2. Map payload properties onto the embedded store.Tank base sub-struct fields
	tankCreation.Tank.TankName = payload.TankName
	tankCreation.Tank.Strain = payload.Strain
	tankCreation.Tank.AvgBodyWeightAtStockingGrams = payload.AvgBodyWeightAtStockingGrams
	tankCreation.Tank.NumberStockedPcs = payload.NumberStockedPcs
	tankCreation.Tank.SalinityPercentage = payload.SalinityPercentage
	tankCreation.Tank.UserId = user.Id // Link the tank to the creator's user ID for ownership tracking

	// 3. Conditionally initialize the nested metrics if present in request payload
	if payload.InitialHusbandryData != nil {
		tankCreation.TankInitialHusbandryData = &store.TankInitialHusbandryData{
			ObservationTimestamp:    time.Now(), // Captures the exact creation timeline marker
			WaterTemperatureCelsius: payload.InitialHusbandryData.WaterTemperatureCelsius,
			DissolvedOxygenMgPerL:   payload.InitialHusbandryData.DissolvedOxygenMgPerL,
			PhValue:                 payload.InitialHusbandryData.PhValue,
			Nh4AmmoniaMgPerL:        payload.InitialHusbandryData.Nh4AmmoniaMgPerL,
			No2NitriteMgPerL:        payload.InitialHusbandryData.No2NitriteMgPerL,
			AlkalinityMgPerL:        payload.InitialHusbandryData.AlkalinityMgPerL,
		}
	}

	// 4. Pass the newly composed structural fields down into the transactional database layer method
	if err := app.store.Tanks.CreateWithInitialHusbandryData(r.Context(), &tankCreation); err != nil {
		wrappedErr := fmt.Errorf("failed to create tank with initial husbandry data: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 5. Construct the output data response matching the structural schema contract
	responsePayload := CreateTankResponse{
		Tank:           tankCreation.Tank,                     // Extracts only the core tank fields
		InitialMetrics: tankCreation.TankInitialHusbandryData, // Extracts the metrics object separately
	}

	// 6. Return response back using HTTP 201 Status Created
	if err := app.jsonResponse(w, http.StatusCreated, "Tank created successfully", responsePayload); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling successful outbox transaction packet to client: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}

// deleteTankHandler Purges a specific tank asset tracking entry completely from the system
//
//	@Summary		Delete an owned shrimp tank
//	@Description	Permanently deletes a tank asset and cascades to drop all its nested logging records. Enforces strict tenancy validation checking against the caller's secure context credentials.
//	@Tags			Tanks
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int64									true	"The database primary key increment sequence assigned to the target tank"
//	@Success		200	{object}	EnvelopeSuccessResponse{data=string}	"Tank and associated records deleted successfully"
//	@Failure		400	{object}	EnvelopeErrorResponse					"Invalid URL path parameter conversion format"
//	@Failure		401	{object}	EnvelopeErrorResponse					"Missing, invalid, or expired session signature authorization credentials"
//	@Failure		404	{object}	EnvelopeErrorResponse					"Target asset not found or access permission restriction violation"
//	@Failure		500	{object}	EnvelopeErrorResponse					"Internal backend, resource lock timeout, or storage layer exceptions"
//	@Router			/v1/tanks/{id} [delete]
func (app *application) deleteTankHandler(w http.ResponseWriter, r *http.Request) {
	user := app.getUserFromContext(r)

	// 1. Extract and parse the tank ID from the URL pathway string parameters
	idParam := chi.URLParam(r, "id")
	tankId, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || tankId < 1 {
		app.badRequestResponse(w, r, fmt.Errorf("invalid tank ID parameter format"))
		return
	}

	// 2. Dispatch deletion downstream into the secure database repository abstraction layer
	if err := app.store.Tanks.DeleteTank(r.Context(), tankId, user.Id); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			// Returning a 404 Not Found prevents malicious actors from brute-forcing tank IDs to check ownership mappings
			wrappedErr := fmt.Errorf("tank with ID %d not found or the user is not the owner: %w", tankId, err)
			app.notFoundResponse(w, r, wrappedErr)
		default:
			wrappedErr := fmt.Errorf("failed executing tank purge operations transaction chain: %w", err)
			app.internalServerError(w, r, wrappedErr)
		}
		return
	}

	// 3. Dispatch a clean confirmation back to the frontend mobile wrapper application layer
	if err := app.jsonResponse(w, http.StatusOK, "Tank deleted successfully", nil); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling successful outbox confirmation packet to client: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}

// getUserTanksHandler Retrieves an array profile of all tanks including nested historical logging records
//
//	@Summary		Get user tanks with historical logs
//	@Description	Fetches a detailed catalog graph tracking every tank belonging strictly to the requesting user context, embedding a chronological sub-array array profile of historical husbandry data metrics.
//	@Tags			Tanks
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	EnvelopeSuccessResponse{data=[]store.TankWithHusbandryHistory}	"Complete tank and historical operational metrics dashboard retrieved successfully"
//	@Failure		401	{object}	EnvelopeErrorResponse											"Missing, invalid, or expired session token credentials"
//	@Failure		500	{object}	EnvelopeErrorResponse											"Internal runtime database query timeouts or connection pool resource exceptions"
//	@Router			/v1/tanks [get]
func (app *application) getAllUserTanksHandler(w http.ResponseWriter, r *http.Request) {
	user := app.getUserFromContext(r)

	// 1. Extract the complex relational payload matrix graph from the storage layer
	tanksWithHistory, err := app.store.Tanks.GetUserTanksWithHistory(r.Context(), user.Id)
	if err != nil {
		wrappedErr := fmt.Errorf("failed compiling full asset profile ledger graphs for user context: %w", err)
		app.internalServerError(w, r, wrappedErr)
		return
	}

	// 2. Return payload inside the secure network architecture success envelope mapping format
	if err := app.jsonResponse(w, http.StatusOK, "User tanks with history retrieved successfully", tanksWithHistory); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling aggregate tank history objects out to client: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}

// getTankByIdHandler Compiles an inclusive asset tracking profile map for a singular target tank id
//
//	@Summary		Get details for a specific tank
//	@Description	Loads full contextual structural details and a chronological array grid of environmental records matching a specific tank primary key sequence. Enforces absolute tenancy validation.
//	@Tags			Tanks
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int64															true	"The database primary key increment sequence assigned to the target tank"
//	@Success		200	{object}	EnvelopeSuccessResponse{data=store.TankWithHusbandryHistory}	"Tank record data structure profile compiled successfully"
//	@Failure		400	{object}	EnvelopeErrorResponse											"Malformed URL path conversion parameters"
//	@Failure		401	{object}	EnvelopeErrorResponse											"Missing, invalid, or expired session authentication context"
//	@Failure		404	{object}	EnvelopeErrorResponse											"Target asset profile not found or permission restriction breach"
//	@Failure		500	{object}	EnvelopeErrorResponse											"Internal backend, resource pool lock, or storage transaction exceptions"
//	@Router			/v1/tanks/{id} [get]
func (app *application) getTankByIdHandler(w http.ResponseWriter, r *http.Request) {
	user := app.getUserFromContext(r)

	// 1. Extract path route parameters and convert string to int64 safely
	idParam := chi.URLParam(r, "id")
	tankId, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || tankId < 1 {
		app.badRequestResponse(w, r, fmt.Errorf("invalid tank ID parameter format"))
		return
	}

	// 2. Fetch the aggregate entity graph from the repository
	tankWithHistory, err := app.store.Tanks.GetByTankAndUserId(r.Context(), tankId, user.Id)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			wrappedErr := fmt.Errorf("tank with ID %d not found or the user is not the owner: %w", tankId, err)
			app.notFoundResponse(w, r, wrappedErr)
		default:
			wrappedErr := fmt.Errorf("failed locating target aggregate tank history ledger: %w", err)
			app.internalServerError(w, r, wrappedErr)
		}
		return
	}

	// 3. Dispatch data back to the mobile layout pipeline wrapper context
	if err := app.jsonResponse(w, http.StatusOK, "Tank data retrieved successfully", tankWithHistory); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling object telemetry data back to client: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}

// updateTankHandler Modifies mutable properties of an owned tank tracking asset entry
//
//	@Summary		Update an owned tank's attributes
//	@Description	Updates only the name, strain, or salinity attributes of a specific tank. Enforces tenancy ownership constraints matching the authenticated session context.
//	@Tags			Tanks
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int64										true	"The database primary key increment sequence assigned to the target tank"
//	@Param			payload	body		UpdateTankRequest							true	"JSON body containing mutable fields allowed for partial modifications"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=store.Tank}	"Tank asset record updated successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse						"Malformed request JSON payload or validation constraint violation"
//	@Failure		401		{object}	EnvelopeErrorResponse						"Missing or expired session authentication context tokens"
//	@Failure		404		{object}	EnvelopeErrorResponse						"Target asset profile not found or multi-tenancy access breach"
//	@Failure		500		{object}	EnvelopeErrorResponse						"Internal backend, resource pool exhaustion, or storage pipeline exceptions"
//	@Router			/v1/tanks/{id} [patch]
func (app *application) updateTankHandler(w http.ResponseWriter, r *http.Request) {
	user := app.getUserFromContext(r)

	// 1. Extract path route parameters and convert string to int64 safely
	idParam := chi.URLParam(r, "id")
	tankId, err := strconv.ParseInt(idParam, 10, 64)
	if err != nil || tankId < 1 {
		app.badRequestResponse(w, r, fmt.Errorf("invalid tank ID parameter format"))
		return
	}

	// 2. Parse outbox partial JSON changes
	var payload UpdateTankRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("failed parsing inbound updates layout: %w", err))
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("validation constraints violation: %w", err))
		return
	}

	// 3. Fetch the current state of the tank to allow safe partial patching
	// This utilizes the repository function we built in the previous step
	currentProfile, err := app.store.Tanks.GetByTankAndUserId(r.Context(), tankId, user.Id)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			wrappedErr := fmt.Errorf("tank with ID %d not found or the user is not the owner: %w", tankId, err)
			app.notFoundResponse(w, r, wrappedErr)
		default:
			wrappedErr := fmt.Errorf("failed verifying target asset integrity: %w", err)
			app.internalServerError(w, r, wrappedErr)
		}
		return
	}

	// 4. Bind changes conditionally onto the core tank object
	patchedTank := currentProfile.Tank

	if payload.TankName != nil {
		patchedTank.TankName = *payload.TankName
	}
	if payload.Strain != nil {
		patchedTank.Strain = *payload.Strain
	}
	if payload.SalinityPercentage != nil {
		patchedTank.SalinityPercentage = payload.SalinityPercentage
	}

	// 5. Execute persistence updates down inside the storage repository layer
	if err := app.store.Tanks.UpdateTank(r.Context(), &patchedTank); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			wrappedErr := fmt.Errorf("tank with ID %d not found or the user is not the owner: %w", tankId, err)
			app.notFoundResponse(w, r, wrappedErr)
		default:
			wrappedErr := fmt.Errorf("failed processing asset updating transaction sequence: %w", err)
			app.internalServerError(w, r, wrappedErr)
		}
		return
	}

	// 6. Return response back using HTTP 200 OK along with the patched data structure
	if err := app.jsonResponse(w, http.StatusOK, "Tank updated successfully", patchedTank); err != nil {
		wrappedErr := fmt.Errorf("failed marshalling updated state packet out to client: %w", err)
		app.internalServerError(w, r, wrappedErr)
	}
}

// type CreateTankRequestPayload struct {
//     TankName                string   `json:"tankName" validate:"required,max=100"`
//     Strain                  string   `json:"strain" validate:"required,oneof=sis-1 sis-2 sis-3 sis-4"`
//     AvgBodyWeightAtStocking float64  `json:"avgBodyWeightAtStocking" validate:"required,gt=0"`
//     NumberStocked           int32    `json:"numberStocked" validate:"required,gte=0"`
//     WaterTemperature        *float64 `json:"waterTemperature,omitempty" validate:"omitempty"`
//     Salinity                *float64 `json:"salinity,omitempty" validate:"omitempty,gte=0"`
//     DissolvedOxygen         *float64 `json:"dissolvedOxygen,omitempty" validate:"omitempty"`
//     PH                      *float64 `json:"ph,omitempty" validate:"omitempty"`
//     NH4Ammonia              *float64 `json:"nh4Ammonia,omitempty" validate:"omitempty"`
//     NO2Nitrite              *float64 `json:"no2Nitrite,omitempty" validate:"omitempty"`
//     Alkalinity              *float64 `json:"alkalinity,omitempty" validate:"omitempty"`
// }

// type CreateTankResponse struct {
//     Id        int64     `json:"id"`
//     CreatedAt time.Time `json:"createdAt"`
// }

// type TankResponse struct {
//     Id                         int64        `json:"id"`
//     TankName                   string       `json:"tankName"`
//     Strain                     string       `json:"strain"`
//     AvgBodyWeightAtStocking    float64      `json:"avgBodyWeightAtStocking"`
//     NumberStocked              int32        `json:"numberStocked"`
//     WaterTemperature           *float64     `json:"waterTemperature,omitempty"`
//     Salinity                   *float64     `json:"salinity,omitempty"`
//     DissolvedOxygen            *float64     `json:"dissolvedOxygen,omitempty"`
//     PH                         *float64     `json:"ph,omitempty"`
//     NH4Ammonia                 *float64     `json:"nh4Ammonia,omitempty"`
//     NO2Nitrite                 *float64     `json:"no2Nitrite,omitempty"`
//     Alkalinity                 *float64     `json:"alkalinity,omitempty"`
//     CreatedAt                  time.Time    `json:"createdAt"`
// }

// // CreateTankHandler Initializes a new aqua culture containment profile in the storage matrix
// //
// //  @Summary        Register and configure a new shrimp tank
// //  @Description    Validates incoming metrics configurations and provisions an authenticated asset tracking boundary
// //  @Tags           Tanks
// //  @Accept         json
// //  @Produce        json
// //  @Param          Authorization   header      string                                          true    "Bearer {token}"
// //  @Param          payload         body        CreateTankRequestPayload                        true    "Inbound structural dataset matching asset configuration matrices"
// //  @Success        201             {object}    EnvelopeSuccessResponse{data=CreateTankResponse} "Tank record initialized successfully"
// //  @Failure        400             {object}    EnvelopeErrorResponse                           "Malformed request payload structural schema validation constraints violation"
// //  @Failure        401             {object}    EnvelopeErrorResponse                           "Missing, invalid, or expired cryptographic authentication session token parameters"
// //  @Failure        403             {object}    EnvelopeErrorResponse                           "Unauthorized role tier interaction: restricted to target permissions matrix"
// //  @Failure        500             {object}    EnvelopeErrorResponse                           "Internal database query pipeline failure or runtime exception encountered"
// //  @Router         /v1/tanks [post]
// func (app *application) createTankHandler(w http.ResponseWriter, r *http.Request) {
//     // 1. Recover the pre-verified context tracking identity profile
//     user := app.getUserFromContext(r)

//     var payload CreateTankRequestPayload

//     // 2. Decode the incoming JSON transport stream payload
//     if err := readJSON(w, r, &payload); err != nil {
//         wrappedErr := fmt.Errorf("failed parsing/reading inbound tank configuration JSON payload: %w", err)
//         app.badRequestResponse(w, r, wrappedErr)
//         return
//     }

//     // 3. Execute strict reflection evaluation against formatting constraints rules
//     if err := Validate.Struct(payload); err != nil {
//         wrappedErr := fmt.Errorf("inbound configuration payload failed structural schema validation rules: %w", err)
//         app.badRequestResponse(w, r, wrappedErr)
//         return
//     }

//     // 4. Map parameters to domain database inputs wrapper maps
//     // (We pass pointers directly into your query writer model layer)
//     tank := &store.Tank{
//         TankName:                payload.TankName,
//         Strain:                  store.ShrimpStrain(payload.Strain),
//         AvgBodyWeightAtStocking: payload.AvgBodyWeightAtStocking,
//         NumberStocked:           payload.NumberStocked,
//         WaterTemperature:        payload.WaterTemperature,
//         Salinity:                payload.Salinity,
//         DissolvedOxygen:         payload.DissolvedOxygen,
//         PH:                      payload.PH,
//         NH4Ammonia:              payload.NH4Ammonia,
//         NO2Nitrite:              payload.NO2Nitrite,
//         Alkalinity:              payload.Alkalinity,
//     }

//     // 5. Fire your persistence model query routines (Passing the context trace safely down)
//     if err := app.store.Tanks.CreateTank(r.Context(), tank); err != nil {
//         wrappedErr := fmt.Errorf("failed executing database transaction insert pipeline for tank allocation: %w", err)
//         app.internalServerError(w, r, wrappedErr)
//         return
//     }

//     app.logger.Infow("new aquaculture containment perimeter established successfully", "tank_id", tank.Id, "creator_id", user.Id)

//     responseData := CreateTankResponse{
//         Id:        tank.Id,
//         CreatedAt: tank.CreatedAt,
//     }

//     // 6. Return response packet out using the compliant JSON wrapper format (HTTP 201 Created)
//     if err := app.jsonResponse(w, http.StatusCreated, "Tank profile provisioned and recorded successfully.", responseData); err != nil {
//         wrappedErr := fmt.Errorf("failed marshalling configuration confirmation footprint stream back to client: %w", err)
//         app.internalServerError(w, r, wrappedErr)
//     }
// }

// // ListTanksHandler Retrieves all registered aqua culture containment perimeters
// //
// //  @Summary        List all tanks
// //  @Description    Fetches the comprehensive collection of active asset configurations from the storage matrix
// //  @Tags           Tanks
// //  @Accept         json
// //  @Produce        json
// //  @Param          Authorization   header      string                                  true    "Bearer {token}"
// //  @Success        200             {object}    EnvelopeSuccessResponse{data=[]TankResponse} "Collection of tank assets retrieved successfully"
// //  @Failure        401             {object}    EnvelopeErrorResponse                   "Missing, invalid, or expired cryptographic authentication session token parameters"
// //  @Failure        403             {object}    EnvelopeErrorResponse                   "Unauthorized role tier interaction: restricted to target permissions matrix"
// //  @Failure        500             {object}    EnvelopeErrorResponse                   "Internal database query pipeline failure or runtime exception encountered"
// //  @Router         /v1/tanks [get]
// func (app *application) listTanksHandler(w http.ResponseWriter, r *http.Request) {
//     // 1. Recover the pre-verified context tracking identity profile
//     user := app.getUserFromContext(r)

//     // 2. Fetch the records using the database repository method
//     tanks, err := app.store.Tanks.GetAllTanks(r.Context())
//     if err != nil {
//         wrappedErr := fmt.Errorf("failed executing database scan select queries for tanks collection: %w", err)
//         app.internalServerError(w, r, wrappedErr)
//         return
//     }

//     // 3. Initialize an empty slice so that if there are zero tanks, the API responds with [] instead of null
//     tanksList := make([]TankResponse, 0, len(tanks))

//     // 4. Map the domain database models directly to our lightweight transport responses
//     for _, t := range tanks {
//         tanksList = append(tanksList, TankResponse{
//             Id:                      t.Id,
//             TankName:                t.TankName,
//             Strain:                  string(t.Strain), // Convert our custom type back to plain string
//             AvgBodyWeightAtStocking: t.AvgBodyWeightAtStocking,
//             NumberStocked:           t.NumberStocked,
//             WaterTemperature:        t.WaterTemperature,
//             Salinity:                t.Salinity,
//             DissolvedOxygen:         t.DissolvedOxygen,
//             PH:                      t.PH,
//             NH4Ammonia:              t.NH4Ammonia,
//             NO2Nitrite:              t.NO2Nitrite,
//             Alkalinity:              t.Alkalinity,
//             CreatedAt:               t.CreatedAt,
//         })
//     }

//     app.logger.Infow("successfully pulled records stream from data matrix", "count", len(tanksList), "requester_id", user.Id)

//     // 5. Send out using your unified JSON response layout
//     if err := app.jsonResponse(w, http.StatusOK, "Tanks collection retrieved successfully.", tanksList); err != nil {
//         wrappedErr := fmt.Errorf("failed marshalling data collections back to client footprint stream: %w", err)
//         app.internalServerError(w, r, wrappedErr)
//     }
// }

// getAquacultureOverviewHandler compiles telemetry metrics, water parameters, and nutritional inputs
//
//	@Summary		Get tank aquaculture analytical metrics overview
//	@Description	Returns days since creation, current average body weight, and an aggregated timeline list (daily or hourly metrics) matching optional filter triggers.
//	@Tags			Tanks
//	@Accept			json
//	@Produce		json
//	@Param			tankId	path		int64													true	"Target tank identifier primary key"
//	@Param			payload	body		GetAquacultureOverviewRequest							true	"JSON analytical parameters filters"
//	@Success		200		{object}	EnvelopeSuccessResponse{data=store.TankAnalyticsReport}	"Telemetry statistics matrix compiled successfully"
//	@Failure		400		{object}	EnvelopeErrorResponse									"Invalid dates format, future data blocks, or chronological range inversions"
//	@Failure		404		{object}	EnvelopeErrorResponse									"Target tank asset profile not found or multi-tenancy isolation breach"
//	@Failure		500		{object}	EnvelopeErrorResponse									"Internal database aggregation query pipeline failure"
//	@Router			/v1/tanks/aquaculture-overview/{tankId} [post]
func (app *application) getAquacultureOverviewHandler(w http.ResponseWriter, r *http.Request) {
	user := app.getUserFromContext(r)

	// Since we are looking up data for a tank, let's look for a tankId.
	// We can check query parameters or request headers if it's sent as a contextual filter parameter.
	// For this setup, we will extract it from a query string param (e.g., /tanks/aquaculture-overview?tankId=42)
	tankIdParam := chi.URLParam(r, "tankId")
	tankId, err := strconv.ParseInt(tankIdParam, 10, 64)
	if err != nil || tankId < 1 {
		app.badRequestResponse(w, r, fmt.Errorf("invalid tank ID parameter format"))
		return
	}

	var payload GetAquacultureOverviewRequest
	if err := readJSON(w, r, &payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("malformed JSON structural footprint: %w", err))
		return
	}

	if err := Validate.Struct(payload); err != nil {
		app.badRequestResponse(w, r, fmt.Errorf("validation constraint layout rules breach: %w", err))
		return
	}

	start := payload.RangeStart
	end := payload.RangeEnd

	// If hourlyView is true, overwrite the start to match hour 0 of the end date range parameter
	if payload.HourlyView {
		start = time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, end.Location())
		end = time.Date(end.Year(), end.Month(), end.Day(), 23, 59, 59, 999999999, end.Location())
	} else {
		if end.Before(start) {
			app.badRequestResponse(w, r, fmt.Errorf("chronological logic violation: rangeEnd cannot occur before rangeStart"))
			return
		}
	}

	// Fetch telemetry statistics from storage layer repository (verifies user isolation tenancy)
	report, err := app.store.EstimatedHarvests.GetTankAquacultureOverView(r.Context(), tankId, user.Id, start, end, payload.HourlyView, payload.FeedingInfo)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			wrappedErr := fmt.Errorf("tank with ID %d not found or the user is not the owner: %w", tankId, err)
			app.notFoundResponse(w, r, wrappedErr)
		default:
			app.internalServerError(w, r, fmt.Errorf("failed accumulating aquaculture overview metrics: %w", err))
		}
		return
	}

	if err := app.jsonResponse(w, http.StatusOK, "Analytics telemetry metrics compiled successfully", report); err != nil {
		app.internalServerError(w, r, err)
	}
}
