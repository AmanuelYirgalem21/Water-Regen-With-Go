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
    if err := app.store.Tanks.Insert(r.Context(), tank); err != nil {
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