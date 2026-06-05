package main

import (
	"time"
	"net/http"
	"fmt"

	"github.com/waterregen/backend/internal/store"

)

type CreateTankRequestPayload struct {
    TankName                string   `json:"tankName" validate:"required,max=100"`
    Strain                  string   `json:"strain" validate:"required,oneof=sis-1 sis-2 sis-3 sis-4"`
    AvgBodyWeightAtStocking float64  `json:"avgBodyWeightAtStocking" validate:"required,gt=0"`
    NumberStocked           int32    `json:"numberStocked" validate:"required,gte=0"`
    WaterTemperature        *float64 `json:"waterTemperature,omitempty" validate:"omitempty"`
    Salinity                *float64 `json:"salinity,omitempty" validate:"omitempty,gte=0"`
    DissolvedOxygen         *float64 `json:"dissolvedOxygen,omitempty" validate:"omitempty"`
    PH                      *float64 `json:"ph,omitempty" validate:"omitempty"`
    NH4Ammonia              *float64 `json:"nh4Ammonia,omitempty" validate:"omitempty"`
    NO2Nitrite              *float64 `json:"no2Nitrite,omitempty" validate:"omitempty"`
    Alkalinity              *float64 `json:"alkalinity,omitempty" validate:"omitempty"`
}

type CreateTankResponse struct {
    Id        int64     `json:"id"`
    CreatedAt time.Time `json:"createdAt"`
}

type TankResponse struct {
    Id                         int64        `json:"id"`
    TankName                   string       `json:"tankName"`
    Strain                     string       `json:"strain"`
    AvgBodyWeightAtStocking    float64      `json:"avgBodyWeightAtStocking"`
    NumberStocked              int32        `json:"numberStocked"`
    WaterTemperature           *float64     `json:"waterTemperature,omitempty"`
    Salinity                   *float64     `json:"salinity,omitempty"`
    DissolvedOxygen            *float64     `json:"dissolvedOxygen,omitempty"`
    PH                         *float64     `json:"ph,omitempty"`
    NH4Ammonia                 *float64     `json:"nh4Ammonia,omitempty"`
    NO2Nitrite                 *float64     `json:"no2Nitrite,omitempty"`
    Alkalinity                 *float64     `json:"alkalinity,omitempty"`
    CreatedAt                  time.Time    `json:"createdAt"`
}

// CreateTankHandler Initializes a new aqua culture containment profile in the storage matrix
//
//  @Summary        Register and configure a new shrimp tank
//  @Description    Validates incoming metrics configurations and provisions an authenticated asset tracking boundary
//  @Tags           Tanks
//  @Accept         json
//  @Produce        json
//  @Param          Authorization   header      string                                          true    "Bearer {token}"
//  @Param          payload         body        CreateTankRequestPayload                        true    "Inbound structural dataset matching asset configuration matrices"
//  @Success        201             {object}    EnvelopeSuccessResponse{data=CreateTankResponse} "Tank record initialized successfully"
//  @Failure        400             {object}    EnvelopeErrorResponse                           "Malformed request payload structural schema validation constraints violation"
//  @Failure        401             {object}    EnvelopeErrorResponse                           "Missing, invalid, or expired cryptographic authentication session token parameters"
//  @Failure        403             {object}    EnvelopeErrorResponse                           "Unauthorized role tier interaction: restricted to target permissions matrix"
//  @Failure        500             {object}    EnvelopeErrorResponse                           "Internal database query pipeline failure or runtime exception encountered"
//  @Router         /v1/tanks [post]
func (app *application) createTankHandler(w http.ResponseWriter, r *http.Request) {
    // 1. Recover the pre-verified context tracking identity profile
    user := app.getUserFromContext(r)

    var payload CreateTankRequestPayload

    // 2. Decode the incoming JSON transport stream payload
    if err := readJSON(w, r, &payload); err != nil {
        wrappedErr := fmt.Errorf("failed parsing/reading inbound tank configuration JSON payload: %w", err)
        app.badRequestResponse(w, r, wrappedErr)
        return
    }

    // 3. Execute strict reflection evaluation against formatting constraints rules
    if err := Validate.Struct(payload); err != nil {
        wrappedErr := fmt.Errorf("inbound configuration payload failed structural schema validation rules: %w", err)
        app.badRequestResponse(w, r, wrappedErr)
        return
    }

    // 4. Map parameters to domain database inputs wrapper maps
    // (We pass pointers directly into your query writer model layer)
    tank := &store.Tank{
        TankName:                payload.TankName,
        Strain:                  store.ShrimpStrain(payload.Strain),
        AvgBodyWeightAtStocking: payload.AvgBodyWeightAtStocking,
        NumberStocked:           payload.NumberStocked,
        WaterTemperature:        payload.WaterTemperature,
        Salinity:                payload.Salinity,
        DissolvedOxygen:         payload.DissolvedOxygen,
        PH:                      payload.PH,
        NH4Ammonia:              payload.NH4Ammonia,
        NO2Nitrite:              payload.NO2Nitrite,
        Alkalinity:              payload.Alkalinity,
    }

    // 5. Fire your persistence model query routines (Passing the context trace safely down)
    if err := app.store.Tanks.CreateTank(r.Context(), tank); err != nil {
        wrappedErr := fmt.Errorf("failed executing database transaction insert pipeline for tank allocation: %w", err)
        app.internalServerError(w, r, wrappedErr)
        return
    }

    app.logger.Infow("new aquaculture containment perimeter established successfully", "tank_id", tank.Id, "creator_id", user.Id)

    responseData := CreateTankResponse{
        Id:        tank.Id,
        CreatedAt: tank.CreatedAt,
    }

    // 6. Return response packet out using the compliant JSON wrapper format (HTTP 201 Created)
    if err := app.jsonResponse(w, http.StatusCreated, "Tank profile provisioned and recorded successfully.", responseData); err != nil {
        wrappedErr := fmt.Errorf("failed marshalling configuration confirmation footprint stream back to client: %w", err)
        app.internalServerError(w, r, wrappedErr)
    }
}


// ListTanksHandler Retrieves all registered aqua culture containment perimeters
//
//  @Summary        List all tanks
//  @Description    Fetches the comprehensive collection of active asset configurations from the storage matrix
//  @Tags           Tanks
//  @Accept         json
//  @Produce        json
//  @Param          Authorization   header      string                                  true    "Bearer {token}"
//  @Success        200             {object}    EnvelopeSuccessResponse{data=[]TankResponse} "Collection of tank assets retrieved successfully"
//  @Failure        401             {object}    EnvelopeErrorResponse                   "Missing, invalid, or expired cryptographic authentication session token parameters"
//  @Failure        403             {object}    EnvelopeErrorResponse                   "Unauthorized role tier interaction: restricted to target permissions matrix"
//  @Failure        500             {object}    EnvelopeErrorResponse                   "Internal database query pipeline failure or runtime exception encountered"
//  @Router         /v1/tanks [get]
func (app *application) listTanksHandler(w http.ResponseWriter, r *http.Request) {
    // 1. Recover the pre-verified context tracking identity profile
    user := app.getUserFromContext(r)

    // 2. Fetch the records using the database repository method
    tanks, err := app.store.Tanks.GetAllTanks(r.Context())
    if err != nil {
        wrappedErr := fmt.Errorf("failed executing database scan select queries for tanks collection: %w", err)
        app.internalServerError(w, r, wrappedErr)
        return
    }

    // 3. Initialize an empty slice so that if there are zero tanks, the API responds with [] instead of null
    tanksList := make([]TankResponse, 0, len(tanks))

    // 4. Map the domain database models directly to our lightweight transport responses
    for _, t := range tanks {
        tanksList = append(tanksList, TankResponse{
            Id:                      t.Id,
            TankName:                t.TankName,
            Strain:                  string(t.Strain), // Convert our custom type back to plain string
            AvgBodyWeightAtStocking: t.AvgBodyWeightAtStocking,
            NumberStocked:           t.NumberStocked,
            WaterTemperature:        t.WaterTemperature,
            Salinity:                t.Salinity,
            DissolvedOxygen:         t.DissolvedOxygen,
            PH:                      t.PH,
            NH4Ammonia:              t.NH4Ammonia,
            NO2Nitrite:              t.NO2Nitrite,
            Alkalinity:              t.Alkalinity,
            CreatedAt:               t.CreatedAt,
        })
    }

    app.logger.Infow("successfully pulled records stream from data matrix", "count", len(tanksList), "requester_id", user.Id)

    // 5. Send out using your unified JSON response layout
    if err := app.jsonResponse(w, http.StatusOK, "Tanks collection retrieved successfully.", tanksList); err != nil {
        wrappedErr := fmt.Errorf("failed marshalling data collections back to client footprint stream: %w", err)
        app.internalServerError(w, r, wrappedErr)
    }
}