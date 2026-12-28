package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"sync"
	"testing"
	"time"

	"voxpop/backend/internal/handlers"
	"voxpop/backend/internal/middleware"
	"voxpop/backend/internal/models"
	"voxpop/backend/internal/repositories"
	"voxpop/backend/internal/routes"
	"voxpop/backend/internal/services"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

type inMemorySettingsRepo struct {
	mu       sync.Mutex
	settings map[bson.ObjectID]*models.UserSettings
}

func newInMemorySettingsRepo() *inMemorySettingsRepo {
	return &inMemorySettingsRepo{
		settings: make(map[bson.ObjectID]*models.UserSettings),
	}
}

func (r *inMemorySettingsRepo) FindByUserID(_ context.Context, userID bson.ObjectID) (*models.UserSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	item, ok := r.settings[userID]
	if !ok {
		return nil, nil
	}
	copyItem := *item
	return &copyItem, nil
}

func (r *inMemorySettingsRepo) Upsert(_ context.Context, userID bson.ObjectID, req models.UpdateSettingsRequest) (*models.UserSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	item := &models.UserSettings{
		ID:                 bson.NewObjectID(),
		UserID:             userID,
		ProfilePreferences: req.ProfilePreferences,
		PollDefaults:       req.PollDefaults,
		Notifications:      req.Notifications,
		Appearance:         req.Appearance,
		Sharing:            req.Sharing,
		UpdatedAt:          time.Now().UTC(),
	}
	r.settings[userID] = item
	copyItem := *item
	return &copyItem, nil
}

type inMemoryUserPasswordRepo struct {
	mu    sync.Mutex
	users map[bson.ObjectID]*models.User
}

func newInMemoryUserPasswordRepo() *inMemoryUserPasswordRepo {
	return &inMemoryUserPasswordRepo{
		users: make(map[bson.ObjectID]*models.User),
	}
}

func (r *inMemoryUserPasswordRepo) SeedUser(id bson.ObjectID, email, rawPassword string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(rawPassword), bcrypt.MinCost)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.users[id] = &models.User{
		ID:           id,
		Name:         "Creator",
		Email:        email,
		PasswordHash: string(hash),
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}
	return nil
}

func (r *inMemoryUserPasswordRepo) FindByID(_ context.Context, id bson.ObjectID) (*models.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return nil, repositories.ErrUserNotFound
	}
	copyUser := *u
	return &copyUser, nil
}

func (r *inMemoryUserPasswordRepo) UpdatePasswordHash(_ context.Context, id bson.ObjectID, passwordHash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return repositories.ErrUserNotFound
	}
	u.PasswordHash = passwordHash
	u.UpdatedAt = time.Now().UTC()
	return nil
}

type inMemoryNotificationRepo struct {
	mu    sync.Mutex
	items map[bson.ObjectID]*models.Notification
}

func newInMemoryNotificationRepo() *inMemoryNotificationRepo {
	return &inMemoryNotificationRepo{
		items: make(map[bson.ObjectID]*models.Notification),
	}
}

func (r *inMemoryNotificationRepo) Create(_ context.Context, notification *models.Notification) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if notification.EventKey != "" {
		for _, existing := range r.items {
			if existing.UserID == notification.UserID && existing.EventKey == notification.EventKey {
				return nil
			}
		}
	}
	if notification.ID.IsZero() {
		notification.ID = bson.NewObjectID()
	}
	if notification.CreatedAt.IsZero() {
		notification.CreatedAt = time.Now().UTC()
	}
	copyItem := *notification
	r.items[copyItem.ID] = &copyItem
	return nil
}

func (r *inMemoryNotificationRepo) filteredSorted(userID bson.ObjectID, unreadOnly bool) []models.Notification {
	var list []models.Notification
	for _, item := range r.items {
		if item.UserID != userID {
			continue
		}
		if unreadOnly && item.IsRead {
			continue
		}
		list = append(list, *item)
	}
	sort.Slice(list, func(i, j int) bool {
		if !list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].CreatedAt.After(list[j].CreatedAt)
		}
		return list[i].ID.Hex() > list[j].ID.Hex()
	})
	return list
}

func (r *inMemoryNotificationRepo) FindByUser(_ context.Context, userID bson.ObjectID, unreadOnly bool, page, limit int) ([]models.Notification, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.filteredSorted(userID, unreadOnly)
	start := (page - 1) * limit
	if start >= len(list) {
		return []models.Notification{}, nil
	}
	end := start + limit
	if end > len(list) {
		end = len(list)
	}
	return list[start:end], nil
}

func (r *inMemoryNotificationRepo) CountByUser(_ context.Context, userID bson.ObjectID, unreadOnly bool) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int64(len(r.filteredSorted(userID, unreadOnly))), nil
}

func (r *inMemoryNotificationRepo) CountUnreadByUser(_ context.Context, userID bson.ObjectID) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int64(len(r.filteredSorted(userID, true))), nil
}

func (r *inMemoryNotificationRepo) MarkRead(_ context.Context, id, userID bson.ObjectID) (*models.Notification, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	item, ok := r.items[id]
	if !ok || item.UserID != userID {
		return nil, repositories.ErrNotificationNotFound
	}
	item.IsRead = true
	copyItem := *item
	return &copyItem, nil
}

func (r *inMemoryNotificationRepo) MarkAllRead(_ context.Context, userID bson.ObjectID) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var count int64
	for _, item := range r.items {
		if item.UserID == userID && !item.IsRead {
			item.IsRead = true
			count++
		}
	}
	return count, nil
}

func (r *inMemoryNotificationRepo) Delete(_ context.Context, id, userID bson.ObjectID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	item, ok := r.items[id]
	if !ok || item.UserID != userID {
		return repositories.ErrNotificationNotFound
	}
	delete(r.items, id)
	return nil
}

func setupSettingsAndNotificationRouter(t *testing.T) (*gin.Engine, *services.JWTManager, *inMemoryUserPasswordRepo, *inMemoryNotificationRepo) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	jwtManager, err := services.NewJWTManager("test_jwt_secret_that_is_at_least_32_characters_long", 24*time.Hour)
	if err != nil {
		t.Fatalf("failed to create jwt manager: %v", err)
	}

	settingsRepo := newInMemorySettingsRepo()
	userRepo := newInMemoryUserPasswordRepo()
	notifRepo := newInMemoryNotificationRepo()

	notifService := services.NewNotificationService(notifRepo)
	settingsService := services.NewSettingsService(settingsRepo, userRepo, notifService)

	settingsHandler := handlers.NewSettingsHandler(settingsService)
	notifHandler := handlers.NewNotificationHandler(notifService)

	router := gin.New()
	authMW := middleware.RequireAuth(jwtManager)
	routes.RegisterUserRoutes(router, nil, settingsHandler, authMW)
	routes.RegisterNotificationRoutes(router, notifHandler, authMW)

	return router, jwtManager, userRepo, notifRepo
}

func TestSettingsEndpoints_AuthValidationPersistenceAndIsolation(t *testing.T) {
	router, jwtManager, userRepo, notifRepo := setupSettingsAndNotificationRouter(t)

	creatorA := bson.NewObjectID()
	creatorB := bson.NewObjectID()
	if err := userRepo.SeedUser(creatorA, "creatorA@example.com", "OldPass@123"); err != nil {
		t.Fatalf("seed user A: %v", err)
	}
	if err := userRepo.SeedUser(creatorB, "creatorB@example.com", "OtherPass@123"); err != nil {
		t.Fatalf("seed user B: %v", err)
	}

	tokenA, err := jwtManager.GenerateToken(creatorA.Hex(), "creatorA@example.com")
	if err != nil {
		t.Fatalf("token A: %v", err)
	}
	tokenB, err := jwtManager.GenerateToken(creatorB.Hex(), "creatorB@example.com")
	if err != nil {
		t.Fatalf("token B: %v", err)
	}

	// 1. Unauthenticated GET /api/users/me/settings -> 401
	unauthRec := performAuthJSONRequest(router, http.MethodGet, "/api/users/me/settings", "", nil)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without JWT, got %d: %s", unauthRec.Code, unauthRec.Body.String())
	}

	// 2. Authenticated GET /api/users/me/settings -> 200 with defaults
	getRec := performAuthJSONRequest(router, http.MethodGet, "/api/users/me/settings", tokenA, nil)
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET settings, got %d: %s", getRec.Code, getRec.Body.String())
	}
	var getEnv struct {
		Success bool                `json:"success"`
		Data    models.UserSettings `json:"data"`
	}
	if err := json.Unmarshal(getRec.Body.Bytes(), &getEnv); err != nil {
		t.Fatalf("decode GET settings: %v", err)
	}
	if getEnv.Data.PollDefaults.DefaultDuration != "24 Hours" {
		t.Fatalf("expected default duration '24 Hours', got %q", getEnv.Data.PollDefaults.DefaultDuration)
	}

	// 3. Invalid enum on PUT /api/users/me/settings -> 400
	invalidPayload := models.DefaultUserSettings(creatorA)
	invalidPayload.PollDefaults.DefaultDuration = "99 Years"
	badEnumRec := performAuthJSONRequest(router, http.MethodPut, "/api/users/me/settings", tokenA, invalidPayload)
	if badEnumRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid enum, got %d: %s", badEnumRec.Code, badEnumRec.Body.String())
	}

	// 4. Unknown / privileged field rejected by DisallowUnknownFields() -> 400
	unknownFieldPayload := map[string]any{
		"userId": creatorB.Hex(),
		"appearance": map[string]any{
			"density":   "compact",
			"animation": "reduced",
		},
	}
	unknownRec := performAuthJSONRequest(router, http.MethodPut, "/api/users/me/settings", tokenA, unknownFieldPayload)
	if unknownRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on unknown field, got %d: %s", unknownRec.Code, unknownRec.Body.String())
	}

	// 5. Valid PUT /api/users/me/settings -> 200 and isolated from Creator B
	validReq := models.UpdateSettingsRequest{
		ProfilePreferences: getEnv.Data.ProfilePreferences,
		PollDefaults:       getEnv.Data.PollDefaults,
		Notifications:      getEnv.Data.Notifications,
		Appearance: models.AppearanceSettings{
			Density:   "compact",
			Animation: "reduced",
		},
		Sharing: getEnv.Data.Sharing,
	}
	validReq.PollDefaults.DefaultDuration = "7 Days"

	putRec := performAuthJSONRequest(router, http.MethodPut, "/api/users/me/settings", tokenA, validReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on PUT settings, got %d: %s", putRec.Code, putRec.Body.String())
	}

	// Creator B should still see defaults, not Creator A's updated settings
	getBRec := performAuthJSONRequest(router, http.MethodGet, "/api/users/me/settings", tokenB, nil)
	if getBRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for creator B, got %d", getBRec.Code)
	}
	var getBEnv struct {
		Data models.UserSettings `json:"data"`
	}
	if err := json.Unmarshal(getBRec.Body.Bytes(), &getBEnv); err != nil {
		t.Fatalf("decode creator B settings: %v", err)
	}
	if getBEnv.Data.Appearance.Density != "comfortable" {
		t.Fatalf("expected creator B density 'comfortable', got %q", getBEnv.Data.Appearance.Density)
	}

	// 6. Wrong current password -> 401
	wrongPassRec := performAuthJSONRequest(router, http.MethodPost, "/api/users/me/password", tokenA, models.ChangePasswordRequest{
		CurrentPassword: "WrongPassword@1",
		NewPassword:     "NewPass@1234",
	})
	if wrongPassRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong current password, got %d: %s", wrongPassRec.Code, wrongPassRec.Body.String())
	}

	// 7. Valid password change -> 200 + password_changed notification emitted
	changePassRec := performAuthJSONRequest(router, http.MethodPost, "/api/users/me/password", tokenA, models.ChangePasswordRequest{
		CurrentPassword: "OldPass@123",
		NewPassword:     "NewPass@1234",
	})
	if changePassRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on password change, got %d: %s", changePassRec.Code, changePassRec.Body.String())
	}
	unreadA, err := notifRepo.CountUnreadByUser(context.Background(), creatorA)
	if err != nil {
		t.Fatalf("count unread A: %v", err)
	}
	if unreadA != 1 {
		t.Fatalf("expected 1 password_changed notification for creator A, got %d", unreadA)
	}
}

func TestNotificationEndpoints_PaginationFilterReadDeleteAndIsolation(t *testing.T) {
	router, jwtManager, _, notifRepo := setupSettingsAndNotificationRouter(t)

	creatorA := bson.NewObjectID()
	creatorB := bson.NewObjectID()

	tokenA, err := jwtManager.GenerateToken(creatorA.Hex(), "creatorA@example.com")
	if err != nil {
		t.Fatalf("token A: %v", err)
	}
	tokenB, err := jwtManager.GenerateToken(creatorB.Hex(), "creatorB@example.com")
	if err != nil {
		t.Fatalf("token B: %v", err)
	}

	baseTime := time.Now().UTC().Add(-10 * time.Minute)
	n1 := &models.Notification{
		ID:        bson.NewObjectID(),
		UserID:    creatorA,
		Type:      models.NotificationAccountWelcome,
		Title:     "Welcome",
		Message:   "Welcome to VOXPOP",
		IsRead:    false,
		CreatedAt: baseTime,
	}
	n2 := &models.Notification{
		ID:        bson.NewObjectID(),
		UserID:    creatorA,
		Type:      models.NotificationPollPublished,
		Title:     "Poll Published",
		Message:   "Poll 1 is live",
		PollSlug:  "poll-one",
		IsRead:    false,
		CreatedAt: baseTime.Add(1 * time.Minute),
	}
	n3 := &models.Notification{
		ID:        bson.NewObjectID(),
		UserID:    creatorA,
		Type:      models.NotificationPollDeleted,
		Title:     "Poll Deleted",
		Message:   "Poll 0 was deleted",
		IsRead:    true,
		CreatedAt: baseTime.Add(2 * time.Minute),
	}
	nB := &models.Notification{
		ID:        bson.NewObjectID(),
		UserID:    creatorB,
		Type:      models.NotificationAccountWelcome,
		Title:     "Welcome B",
		Message:   "Creator B only",
		IsRead:    false,
		CreatedAt: baseTime.Add(3 * time.Minute),
	}

	for _, item := range []*models.Notification{n1, n2, n3, nB} {
		if err := notifRepo.Create(context.Background(), item); err != nil {
			t.Fatalf("seed notification: %v", err)
		}
	}

	// 1. Unauthenticated GET /api/notifications -> 401
	unauthRec := performAuthJSONRequest(router, http.MethodGet, "/api/notifications", "", nil)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without JWT, got %d", unauthRec.Code)
	}

	// 2. Unread count for Creator A -> 2
	countRec := performAuthJSONRequest(router, http.MethodGet, "/api/notifications/unread-count", tokenA, nil)
	if countRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on unread-count, got %d", countRec.Code)
	}
	var countEnv struct {
		Data struct {
			UnreadCount int64 `json:"unreadCount"`
		} `json:"data"`
	}
	if err := json.Unmarshal(countRec.Body.Bytes(), &countEnv); err != nil {
		t.Fatalf("decode unread-count: %v", err)
	}
	if countEnv.Data.UnreadCount != 2 {
		t.Fatalf("expected unreadCount 2, got %d", countEnv.Data.UnreadCount)
	}

	// 3. Pagination & unread=true filter
	listRec := performAuthJSONRequest(router, http.MethodGet, "/api/notifications?unread=true&page=1&limit=1", tokenA, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on list notifications, got %d", listRec.Code)
	}
	var listEnv struct {
		Data models.NotificationListResponse `json:"data"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listEnv); err != nil {
		t.Fatalf("decode list notifications: %v", err)
	}
	if len(listEnv.Data.Notifications) != 1 || listEnv.Data.Pagination.Total != 2 || listEnv.Data.Pagination.TotalPages != 2 {
		t.Fatalf("unexpected pagination/filter result: %+v", listEnv.Data)
	}
	if listEnv.Data.Notifications[0].ID != n2.ID {
		t.Fatalf("expected newest unread notification n2 first, got %s", listEnv.Data.Notifications[0].ID.Hex())
	}

	// 4. Invalid ObjectID on PATCH /read -> 400
	badIDRec := performAuthJSONRequest(router, http.MethodPatch, "/api/notifications/not-an-id/read", tokenA, nil)
	if badIDRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid notification ID, got %d", badIDRec.Code)
	}

	// 5. Cross-owner mark read (Creator B trying to mark Creator A's notification) -> 404
	crossReadRec := performAuthJSONRequest(router, http.MethodPatch, "/api/notifications/"+n1.ID.Hex()+"/read", tokenB, nil)
	if crossReadRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-owner mark read, got %d", crossReadRec.Code)
	}

	// 6. Owner mark read -> 200
	markReadRec := performAuthJSONRequest(router, http.MethodPatch, "/api/notifications/"+n2.ID.Hex()+"/read", tokenA, nil)
	if markReadRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on mark read, got %d", markReadRec.Code)
	}

	// 7. Mark all read for Creator A -> 200, unread becomes 0 (Creator B untouched)
	markAllRec := performAuthJSONRequest(router, http.MethodPatch, "/api/notifications/read-all", tokenA, nil)
	if markAllRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on mark all read, got %d", markAllRec.Code)
	}
	unreadB, _ := notifRepo.CountUnreadByUser(context.Background(), creatorB)
	if unreadB != 1 {
		t.Fatalf("expected creator B unread count to remain 1, got %d", unreadB)
	}

	// 8. Cross-owner delete -> 404, invalid ID delete -> 400, owner delete -> 200
	badDelRec := performAuthJSONRequest(router, http.MethodDelete, "/api/notifications/bad-id", tokenA, nil)
	if badDelRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid delete ID, got %d", badDelRec.Code)
	}
	crossDelRec := performAuthJSONRequest(router, http.MethodDelete, "/api/notifications/"+n1.ID.Hex(), tokenB, nil)
	if crossDelRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-owner delete, got %d", crossDelRec.Code)
	}
	delRec := performAuthJSONRequest(router, http.MethodDelete, "/api/notifications/"+n1.ID.Hex(), tokenA, nil)
	if delRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on owner delete, got %d", delRec.Code)
	}
}

func TestNotificationPreferences_PollPublishAndDeduplication(t *testing.T) {
	ctx := context.Background()
	settingsRepo := newInMemorySettingsRepo()
	notifRepo := newInMemoryNotificationRepo()
	pollRepo := newInMemoryPollRepo()

	notifService := services.NewNotificationService(notifRepo).WithSettingsRepo(settingsRepo)
	pollService := services.NewPollService(pollRepo, "http://localhost:3000").WithNotifier(notifService)

	creator := bson.NewObjectID()

	// 1. Create a draft poll and publish it with default preferences (InApp=true, PollResultsAvailable=true).
	created, err := pollService.CreatePoll(ctx, creator.Hex(), models.CreatePollRequest{
		Question: "Notification Test Poll?",
		Options:  []models.PollOptionInput{{Text: "Yes"}, {Text: "No"}},
	})
	if err != nil {
		t.Fatalf("CreatePoll failed: %v", err)
	}
	published, err := pollService.PublishPoll(ctx, creator.Hex(), created.ID.Hex())
	if err != nil {
		t.Fatalf("PublishPoll failed: %v", err)
	}

	items, err := notifRepo.FindByUser(ctx, creator, false, 1, 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("expected 1 poll_published notification, got %d (err=%v)", len(items), err)
	}
	if items[0].Type != models.NotificationPollPublished || items[0].PollSlug != published.Slug {
		t.Fatalf("unexpected notification payload: %+v", items[0])
	}

	// 2. Duplicate Notify for the same poll_published event is deduplicated via EventKey.
	notifService.Notify(ctx, creator, models.NotificationPollPublished, "Poll published", "Duplicate", created.ID.Hex(), published.Slug)
	countAfterDup, _ := notifRepo.CountByUser(ctx, creator, false)
	if countAfterDup != 1 {
		t.Fatalf("expected duplicate poll_published event to be deduplicated, got count %d", countAfterDup)
	}

	// 3. Disable InApp delivery -> subsequent notifications are suppressed.
	prefs := models.DefaultUserSettings(creator)
	prefs.Notifications.Delivery.InApp = false
	_, _ = settingsRepo.Upsert(ctx, creator, models.UpdateSettingsRequest{
		ProfilePreferences: prefs.ProfilePreferences,
		PollDefaults:       prefs.PollDefaults,
		Notifications:      prefs.Notifications,
		Appearance:         prefs.Appearance,
		Sharing:            prefs.Sharing,
	})
	notifService.Notify(ctx, creator, models.NotificationPasswordChanged, "Password updated", "Should be skipped", "", "")
	countAfterMute, _ := notifRepo.CountByUser(ctx, creator, false)
	if countAfterMute != 1 {
		t.Fatalf("expected muted InApp delivery to suppress notification, got count %d", countAfterMute)
	}

	// 4. Enable InApp, disable SecurityAlerts -> password_changed still suppressed, poll_published allowed.
	prefs.Notifications.Delivery.InApp = true
	prefs.Notifications.AccountActivity.SecurityAlerts = false
	prefs.Notifications.PollActivity.PollResultsAvailable = true
	_, _ = settingsRepo.Upsert(ctx, creator, models.UpdateSettingsRequest{
		ProfilePreferences: prefs.ProfilePreferences,
		PollDefaults:       prefs.PollDefaults,
		Notifications:      prefs.Notifications,
		Appearance:         prefs.Appearance,
		Sharing:            prefs.Sharing,
	})
	notifService.Notify(ctx, creator, models.NotificationPasswordChanged, "Password updated", "Still skipped", "", "")
	countAfterSecMute, _ := notifRepo.CountByUser(ctx, creator, false)
	if countAfterSecMute != 1 {
		t.Fatalf("expected SecurityAlerts=false to suppress password_changed, got count %d", countAfterSecMute)
	}
}
