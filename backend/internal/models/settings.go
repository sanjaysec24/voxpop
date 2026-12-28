package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type ProfilePreferencesSettings struct {
	PublicCreatorProfile      bool `bson:"public_creator_profile" json:"publicCreatorProfile"`
	ShowCreatorStatistics     bool `bson:"show_creator_statistics" json:"showCreatorStatistics"`
	DisplayBioOnPublicProfile bool `bson:"display_bio_on_public_profile" json:"displayBioOnPublicProfile"`
	ShowSkillsAndInterests    bool `bson:"show_skills_and_interests" json:"showSkillsAndInterests"`
}

type PollDefaultSettings struct {
	DefaultDuration         string `bson:"default_duration" json:"defaultDuration"`
	DefaultResultVisibility string `bson:"default_result_visibility" json:"defaultResultVisibility"`
	DefaultPrivacy          string `bson:"default_privacy" json:"defaultPrivacy"`
	AllowMultipleSelections bool   `bson:"allow_multiple_selections" json:"allowMultipleSelections"`
	AllowAnonymousVoting    bool   `bson:"allow_anonymous_voting" json:"allowAnonymousVoting"`
	ShowVoteCount           bool   `bson:"show_vote_count" json:"showVoteCount"`
	DefaultMaxOptions       int    `bson:"default_max_options" json:"defaultMaxOptions"`
}

type PollActivityNotifPrefs struct {
	NewVotesReceived     bool `bson:"new_votes_received" json:"newVotesReceived"`
	PollReaches100Votes  bool `bson:"poll_reaches_100_votes" json:"pollReaches100Votes"`
	PollReachesDeadline  bool `bson:"poll_reaches_deadline" json:"pollReachesDeadline"`
	PollResultsAvailable bool `bson:"poll_results_available" json:"pollResultsAvailable"`
}

type AccountActivityNotifPrefs struct {
	NewLoginDetected bool `bson:"new_login_detected" json:"newLoginDetected"`
	SecurityAlerts   bool `bson:"security_alerts" json:"securityAlerts"`
	AccountChanges   bool `bson:"account_changes" json:"accountChanges"`
}

type ProductUpdatesNotifPrefs struct {
	NewFeatures           bool `bson:"new_features" json:"newFeatures"`
	PlatformAnnouncements bool `bson:"platform_announcements" json:"platformAnnouncements"`
	ProductUpdates        bool `bson:"product_updates" json:"productUpdates"`
}

type DeliveryNotifPrefs struct {
	InApp bool `bson:"in_app" json:"inApp"`
	Email bool `bson:"email" json:"email"`
}

type NotificationPreferences struct {
	PollActivity    PollActivityNotifPrefs    `bson:"poll_activity" json:"pollActivity"`
	AccountActivity AccountActivityNotifPrefs `bson:"account_activity" json:"accountActivity"`
	ProductUpdates  ProductUpdatesNotifPrefs  `bson:"product_updates" json:"productUpdates"`
	Delivery        DeliveryNotifPrefs        `bson:"delivery" json:"delivery"`
}

type AppearanceSettings struct {
	Density   string `bson:"density" json:"density"`
	Animation string `bson:"animation" json:"animation"`
}

type SharingSettings struct {
	AllowPublicDiscovery        bool `bson:"allow_public_discovery" json:"allowPublicDiscovery"`
	AllowLinkSharing            bool `bson:"allow_link_sharing" json:"allowLinkSharing"`
	EnablePublicVotingByDefault bool `bson:"enable_public_voting_by_default" json:"enablePublicVotingByDefault"`
	DisplayLiveResultsToVoters  bool `bson:"display_live_results_to_voters" json:"displayLiveResultsToVoters"`
	AllowAnonymousParticipation bool `bson:"allow_anonymous_participation" json:"allowAnonymousParticipation"`
}

type UserSettings struct {
	ID                 bson.ObjectID              `bson:"_id,omitempty" json:"-"`
	UserID             bson.ObjectID              `bson:"user_id" json:"-"`
	ProfilePreferences ProfilePreferencesSettings `bson:"profile_preferences" json:"profilePreferences"`
	PollDefaults       PollDefaultSettings        `bson:"poll_defaults" json:"pollDefaults"`
	Notifications      NotificationPreferences    `bson:"notifications" json:"notifications"`
	Appearance         AppearanceSettings         `bson:"appearance" json:"appearance"`
	Sharing            SharingSettings            `bson:"sharing" json:"sharing"`
	UpdatedAt          time.Time                  `bson:"updated_at" json:"updatedAt"`
}

type UpdateSettingsRequest struct {
	ProfilePreferences ProfilePreferencesSettings `json:"profilePreferences"`
	PollDefaults       PollDefaultSettings        `json:"pollDefaults"`
	Notifications      NotificationPreferences    `json:"notifications"`
	Appearance         AppearanceSettings         `json:"appearance"`
	Sharing            SharingSettings            `json:"sharing"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

func DefaultUserSettings(userID bson.ObjectID) UserSettings {
	return UserSettings{
		UserID: userID,
		ProfilePreferences: ProfilePreferencesSettings{
			PublicCreatorProfile:      true,
			ShowCreatorStatistics:     true,
			DisplayBioOnPublicProfile: true,
			ShowSkillsAndInterests:    true,
		},
		PollDefaults: PollDefaultSettings{
			DefaultDuration:         "24 Hours",
			DefaultResultVisibility: "Real-time Results",
			DefaultPrivacy:          "Anyone with Link",
			AllowMultipleSelections: false,
			AllowAnonymousVoting:    true,
			ShowVoteCount:           true,
			DefaultMaxOptions:       4,
		},
		Notifications: NotificationPreferences{
			PollActivity: PollActivityNotifPrefs{
				NewVotesReceived:     true,
				PollReaches100Votes:  true,
				PollReachesDeadline:  true,
				PollResultsAvailable: true,
			},
			AccountActivity: AccountActivityNotifPrefs{
				NewLoginDetected: true,
				SecurityAlerts:   true,
				AccountChanges:   true,
			},
			ProductUpdates: ProductUpdatesNotifPrefs{
				NewFeatures:           true,
				PlatformAnnouncements: true,
				ProductUpdates:        false,
			},
			Delivery: DeliveryNotifPrefs{
				InApp: true,
				Email: false,
			},
		},
		Appearance: AppearanceSettings{
			Density:   "comfortable",
			Animation: "subtle",
		},
		Sharing: SharingSettings{
			AllowPublicDiscovery:        true,
			AllowLinkSharing:            true,
			EnablePublicVotingByDefault: true,
			DisplayLiveResultsToVoters:  true,
			AllowAnonymousParticipation: true,
		},
		UpdatedAt: time.Now().UTC(),
	}
}
