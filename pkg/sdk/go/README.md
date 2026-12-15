# Mainflux Go SDK

Go SDK, a Go driver for Mainflux HTTP API.

Does both system administration (provisioning) and messaging.

## Installation
Import `"github.com/MainfluxLabs/mainflux/sdk/go"` in your Go package.

```
import "github.com/MainfluxLabs/mainflux/pkg/sdk/go"```

Then call SDK Go functions to interact with the system.

## API Reference

```go
FUNCTIONS

func NewSDK(conf Config) SDK

func (sdk mfSDK) CreateUser(u User, token string) (string, error)
    CreateUser - create user

func (sdk mfSDK) GetUser(userID, token string) (User, error)
    GetUser - gets user

func (sdk mfSDK) ListUsers(pm PageMetadata, token string) (UsersPage, error)
    ListUsers - gets list of users.
    
func (sdk mfSDK) CreateToken(user User) (string, error)
    CreateToken - create user token

func (sdk mfSDK) RegisterUser(u User) (string, error)
    RegisterUser - registers mainflux user
    
func (sdk mfSDK) UpdateUser(u User, token string) error
    UpdateUser - update user

func (sdk mfSDK) UpdatePassword(oldPass, newPass, token string) error
    UpdatePassword - update user password

func (sdk mfSDK) GetUserProfile(token string) (User, error)
    GetUserProfile - returns the user identified by the provided token

func (sdk mfSDK) SearchUsers(pm PageMetadata, token string) (UsersPage, error)
    SearchUsers - returns page of users that match the provided criteria

func (sdk mfSDK) VerifyEmail(emailToken string) (string, error)
    VerifyEmail - completes self-registration and returns the ID of the registered user

func (sdk mfSDK) RequestPasswordReset(email string) error
    RequestPasswordReset - sends a password reset link to the provided email

func (sdk mfSDK) ResetPassword(resetToken, password, confPassword string) error
    ResetPassword - sets a new password using the provided password reset token

func (sdk mfSDK) RefreshToken(token string) (string, error)
    RefreshToken - returns a new login token for the session of the provided token

func (sdk mfSDK) EnableUser(id, token string) error
    EnableUser - enables the specified user

func (sdk mfSDK) DisableUser(id, token string) error
    DisableUser - disables the specified user

func (sdk mfSDK) AssignAdminRole(id, token string) error
    AssignAdminRole - assigns the platform admin role to the specified user

func (sdk mfSDK) UnassignAdminRole(id, token string) error
    UnassignAdminRole - unassigns the platform admin role from the specified user

func (sdk mfSDK) ImpersonateUser(id, token string) (string, error)
    ImpersonateUser - returns a login token that acts on behalf of the specified user

func (sdk mfSDK) CreatePlatformInvite(pi PlatformInvite, token string) (string, error)
    CreatePlatformInvite - creates and sends a new platform invite and returns its ID

func (sdk mfSDK) GetPlatformInvite(inviteID string) (PlatformInvite, error)
    GetPlatformInvite - retrieves the specified platform invite

func (sdk mfSDK) ListPlatformInvites(pm PageMetadata, token string) (PlatformInvitesPage, error)
    ListPlatformInvites - returns page of platform invites

func (sdk mfSDK) RevokePlatformInvite(inviteID, token string) error
    RevokePlatformInvite - revokes the specified platform invite

func (sdk mfSDK) RegisterByInvite(u User, inviteID string) (string, error)
    RegisterByInvite - registers a user by the specified platform invite and returns the user ID

func (sdk mfSDK) CreateThing(t Thing, profileID, token string) (string, error)
    CreateThing - creates new thing and generates thing UUID

func (sdk mfSDK) CreateThings(things []Thing, profileID, token string) ([]Thing, error)
    CreateThings - registers new things 
	
func (sdk mfSDK) ListThings(pm PageMetadata, token string) (ThingsPage, error)
     ListThings - gets all things
	
func (sdk mfSDK) ListThingsByProfile(prID string, pm PageMetadata, token string) (ThingsPage, error)
    ListThingsByProfile - gets things by profile
	
func (sdk mfSDK) GetThing(id, token string) (Thing, error)
    GetThing - gets thing by id.
    
func (sdk mfSDK) GetThingMetadataByKey(key domain.ThingKey) (Metadata, error)
    GetThingMetadataByKey - gets thing metadata by key.

func (sdk mfSDK) UpdateThing(t Thing, thingID, token string) error
    UpdateThing - updates existing thing
    
func (sdk mfSDK) DeleteThing(id, token string) error
    DeleteThing - removes thing

func (sdk mfSDK) DeleteThings(ids []string, token string) error
    DeleteThings - removes existing things
	
func (sdk mfSDK) IdentifyThing(key domain.ThingKey) (string, error)
     IdentifyThing - validates thing's key and returns its ID
	
func (sdk mfSDK) CreateGroup(g Group, orgID, token string) (string, error)
    CreateGroup - creates new group
	
func (sdk mfSDK) CreateGroups(groups []Group, orgID, token string) ([]Group, error)
    CreateGroups - creates new groups
	
func (sdk mfSDK) DeleteGroup(id, token string) error
    DeleteGroup - deletes users group

func (sdk mfSDK) DeleteGroups(ids []string, token string) error
	DeleteGroups - delete users groups
	
func (sdk mfSDK) ListGroups(meta PageMetadata, token string) (GroupsPage, error)
    ListGroups - returns page of groups
	
func (sdk mfSDK) GetGroup(id, token string) (Group, error)
    GetGroup - returns users group by id
	 
func (sdk mfSDK) ListThingsByGroup(groupID string, pm PageMetadata, token string) (ThingsPage, error)
    ListThingsByGroup - lists things by group

func (sdk mfSDK) GetGroupByThing(thingID, token string) (Group, error)
    GetGroupByThing - retrieves a group by thing
    
func (sdk mfSDK) UpdateGroup(g Group, groupID, token string) error
    UpdateGroup - updates existing group
    
func (sdk mfSDK) CreateProfile(c Profile, groupID, token string) (string, error)
    CreateProfile - creates new profile and generates UUID

func (sdk mfSDK) CreateProfiles(prs []Profile, groupID, token string) ([]Profile, error)
    CreateProfiles - registers new profiles
    
func (sdk mfSDK) ListProfiles(pm PageMetadata, token string) (ProfilesPage, error)
    ListProfiles - gets all profiles

func (sdk mfSDK) GetProfileByThing(thingID, token string) (Profile, error)
    GetProfileByThing - returns profile by thing
    
func (sdk mfSDK) GetProfile(id, token string) (Profile, error)
    GetProfile - gets profile by ID

func (sdk mfSDK) UpdateProfile(c Profile, profileID, token string) error
    UpdateProfile - updates existing profile
    
func (sdk mfSDK) DeleteProfile(id, token string) error
    DeleteProfile - removes profile

func (sdk mfSDK) DeleteProfiles(ids []string, token string) error
    DeleteProfiles - removes existing profiles
    
func (sdk mfSDK) ListProfilesByGroup(groupID string, meta PageMetadata, token string) (ProfilesPage, error)
    ListProfilesByGroup - lists profiles by group
    
func (sdk mfSDK) GetGroupByProfile(profileID, token string) (Group, error)
    GetGroupByProfile - retrieves a group by profile

func (sdk mfSDK) ListProfilesByOrg(orgID string, pm PageMetadata, token string) (ProfilesPage, error)
    ListProfilesByOrg - returns page of profiles that belong to the specified org

func (sdk mfSDK) SearchProfiles(pm PageMetadata, token string) (ProfilesPage, error)
    SearchProfiles - returns page of profiles that match the provided criteria

func (sdk mfSDK) SearchProfilesByGroup(groupID string, pm PageMetadata, token string) (ProfilesPage, error)
    SearchProfilesByGroup - returns page of matching profiles that belong to the specified group

func (sdk mfSDK) SearchProfilesByOrg(orgID string, pm PageMetadata, token string) (ProfilesPage, error)
    SearchProfilesByOrg - returns page of matching profiles that belong to the specified org
    
func (sdk mfSDK) CreateGroupMemberships(gms []GroupMembership, groupID, token string) error
    CreateGroupMemberships - creates memberships to the specified group
    
func (sdk mfSDK) UpdateGroupMemberships(gms []GroupMembership, groupID, token string) error
    UpdateGroupMemberships - updates existing memberships
	
func (sdk mfSDK) RemoveGroupMemberships(ids []string, groupID, token string) error
    RemoveGroupMemberships - removes memberships from the specified group
	
func (sdk mfSDK) ListGroupMemberships(groupID string, pm PageMetadata, token string) (GroupMembershipsPage, error)
    ListGroupMemberships - lists memberships created for a specified group
 
func (sdk mfSDK) CreateOrg(o Org, token string) (string, error)
    CreateOrg - registers new org
	
func (sdk mfSDK) GetOrg(id, token string) (Org, error)
    GetOrg - returns org data by id
	
func (sdk mfSDK) UpdateOrg(o Org, orgID, token string) error
    UpdateOrg - updates existing org

func (sdk mfSDK) DeleteOrg(id, token string) error
    DeleteOrg - removes existing org

func (sdk mfSDK) ListOrgs(meta PageMetadata, token string) (OrgsPage, error)
    ListOrgs - returns page of orgs

func (sdk mfSDK) SearchOrgs(pm PageMetadata, token string) (OrgsPage, error)
    SearchOrgs - returns page of orgs that match the provided criteria

func (sdk mfSDK) DeleteOrgs(ids []string, token string) error
    DeleteOrgs - removes existing orgs

func (sdk mfSDK) GetOrgMembership(memberID, orgID, token string) (OrgMembership, error)
    GetOrgMembership - retrieves a membership for the specified org and member
	
func (sdk mfSDK) CreateOrgMemberships(om []OrgMembership, orgID string, token string) error
    CreateOrgMemberships - creates memberships to the specified org
	
func (sdk mfSDK) RemoveOrgMemberships(memberIDs []string, orgID, token string) error
    RemoveOrgMemberships - removes memberships from the specified org
    
func (sdk mfSDK) UpdateOrgMemberships(oms []OrgMembership, orgID, token string) error
    UpdateOrgMemberships - updates existing memberships

func (sdk mfSDK) ListOrgMemberships(orgID string, pm PageMetadata, token string) (OrgMembershipsPage, error)
    ListOrgMemberships - lists memberships created for a specified org
	
func (sdk mfSDK) CreateWebhooks(whs []Webhook, thingID, token string) ([]Webhook, error)
    CreateWebhooks - creates new webhooks
	
func (sdk mfSDK) ListWebhooksByGroup(groupID, token string) (WebhooksPage, error)
    ListWebhooksByGroup - lists webhooks by group
	
func (sdk mfSDK) GetWebhook(webhookID, token string) (Webhook, error)
    GetWebhook - returns webhook by id
	
func (sdk mfSDK) UpdateWebhook(wh Webhook, webhookID, token string) error
    UpdateWebhook - updates existing webhook
	
func (sdk mfSDK) DeleteWebhooks(ids []string, token string) error
    DeleteWebhooks - removes existing webhooks

func (sdk mfSDK) CreateRules(rules []Rule, groupID, token string) ([]Rule, error)
    CreateRules - creates new rules in the specified group

func (sdk mfSDK) GetRule(id, token string) (Rule, error)
    GetRule - returns rule data by id

func (sdk mfSDK) ListRulesByThing(thingID string, pm PageMetadata, token string) (RulesPage, error)
    ListRulesByThing - lists rules that are assigned to the specified thing

func (sdk mfSDK) ListRulesByGroup(groupID string, pm PageMetadata, token string) (RulesPage, error)
    ListRulesByGroup - lists rules that belong to the specified group

func (sdk mfSDK) ListThingIDsByRule(ruleID, token string) ([]string, error)
    ListThingIDsByRule - lists IDs of things that are assigned to the specified rule

func (sdk mfSDK) UpdateRule(rule Rule, ruleID, token string) error
    UpdateRule - updates existing rule

func (sdk mfSDK) AssignThingsToRule(thingIDs []string, ruleID, token string) error
    AssignThingsToRule - assigns things to the specified rule

func (sdk mfSDK) UnassignThingsFromRule(thingIDs []string, ruleID, token string) error
    UnassignThingsFromRule - unassigns things from the specified rule

func (sdk mfSDK) DeleteRules(ids []string, token string) error
    DeleteRules - removes existing rules

func (sdk mfSDK) ListRuleRunsByRule(ruleID string, pm PageMetadata, token string) (RuleRunsPage, error)
    ListRuleRunsByRule - lists runs of the specified rule

func (sdk mfSDK) ListRuleRunsByThing(thingID string, pm PageMetadata, token string) (RuleRunsPage, error)
    ListRuleRunsByThing - lists rule runs triggered by the specified thing

func (sdk mfSDK) DeleteRuleRuns(ids []string, token string) error
    DeleteRuleRuns - removes existing rule runs

func (sdk mfSDK) CreateScripts(scripts []Script, groupID, token string) ([]Script, error)
    CreateScripts - creates new Lua scripts in the specified group

func (sdk mfSDK) ListScriptsByGroup(groupID string, pm PageMetadata, token string) (ScriptsPage, error)
    ListScriptsByGroup - lists Lua scripts that belong to the specified group

func (sdk mfSDK) GetScript(id, token string) (Script, error)
    GetScript - returns Lua script data by id

func (sdk mfSDK) UpdateScript(script Script, scriptID, token string) error
    UpdateScript - updates existing Lua script

func (sdk mfSDK) DeleteScripts(ids []string, token string) error
    DeleteScripts - removes existing Lua scripts

func (sdk mfSDK) CreateDownlinks(dls []Downlink, thingID, token string) ([]Downlink, error)
    CreateDownlinks - creates new downlinks for the specified thing

func (sdk mfSDK) ListDownlinksByThing(thingID string, pm PageMetadata, token string) (DownlinksPage, error)
    ListDownlinksByThing - lists downlinks of the specified thing

func (sdk mfSDK) ListDownlinksByGroup(groupID string, pm PageMetadata, token string) (DownlinksPage, error)
    ListDownlinksByGroup - lists downlinks that belong to the specified group

func (sdk mfSDK) GetDownlink(id, token string) (Downlink, error)
    GetDownlink - returns downlink data by id

func (sdk mfSDK) UpdateDownlink(downlink Downlink, downlinkID, token string) error
    UpdateDownlink - updates existing downlink

func (sdk mfSDK) DeleteDownlinks(ids []string, token string) error
    DeleteDownlinks - removes existing downlinks

func (sdk mfSDK) CreateModbusClients(clients []ModbusClient, thingID, token string) ([]ModbusClient, error)
    CreateModbusClients - creates new Modbus clients for the specified thing

func (sdk mfSDK) ImportModbusClientFromCSV(client ModbusClient, fields []byte, thingID, token string) (ModbusClient, error)
    ImportModbusClientFromCSV - creates a Modbus client with data fields from a CSV file

func (sdk mfSDK) ImportModbusClientFromJSON(client ModbusClient, fields []byte, thingID, token string) (ModbusClient, error)
    ImportModbusClientFromJSON - creates a Modbus client with data fields from a JSON file

func (sdk mfSDK) ListModbusClientsByThing(thingID string, pm PageMetadata, token string) (ModbusClientsPage, error)
    ListModbusClientsByThing - lists Modbus clients of the specified thing

func (sdk mfSDK) ListModbusClientsByGroup(groupID string, pm PageMetadata, token string) (ModbusClientsPage, error)
    ListModbusClientsByGroup - lists Modbus clients that belong to the specified group

func (sdk mfSDK) GetModbusClient(id, token string) (ModbusClient, error)
    GetModbusClient - returns Modbus client data by id

func (sdk mfSDK) UpdateModbusClient(client ModbusClient, clientID, token string) error
    UpdateModbusClient - updates existing Modbus client

func (sdk mfSDK) DeleteModbusClients(ids []string, token string) error
    DeleteModbusClients - removes existing Modbus clients

func (sdk mfSDK) ReadModbusRegister(register ModbusRegister, token string) (any, error)
    ReadModbusRegister - reads the value of a Modbus register

func (sdk mfSDK) WriteModbusRegister(register ModbusRegister, token string) error
    WriteModbusRegister - writes a value to a Modbus register

func (sdk mfSDK) ListAlarmsByThing(thingID string, pm PageMetadata, token string) (AlarmsPage, error)
    ListAlarmsByThing - lists alarms of the specified thing

func (sdk mfSDK) ListAlarmsByGroup(groupID string, pm PageMetadata, token string) (AlarmsPage, error)
    ListAlarmsByGroup - lists alarms that belong to the specified group

func (sdk mfSDK) ListAlarmsByOrg(orgID string, pm PageMetadata, token string) (AlarmsPage, error)
    ListAlarmsByOrg - lists alarms that belong to the specified organization

func (sdk mfSDK) GetAlarm(id, token string) (Alarm, error)
    GetAlarm - returns alarm data by id

func (sdk mfSDK) UpdateAlarmStatus(status, alarmID, token string) error
    UpdateAlarmStatus - updates the status of existing alarm

func (sdk mfSDK) DeleteAlarms(ids []string, token string) error
    DeleteAlarms - removes existing alarms

func (sdk mfSDK) ExportAlarmsByThing(thingID string, pm PageMetadata, convert, timeFormat, token string) ([]byte, error)
    ExportAlarmsByThing - exports alarms of the specified thing in the requested file format

func (sdk mfSDK) CreateSMTPNotifiers(notifiers []Notifier, groupID, token string) ([]Notifier, error)
    CreateSMTPNotifiers - creates new SMTP notifiers in the specified group

func (sdk mfSDK) ListSMTPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error)
    ListSMTPNotifiersByGroup - lists SMTP notifiers that belong to the specified group

func (sdk mfSDK) SearchSMTPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error)
    SearchSMTPNotifiersByGroup - searches SMTP notifiers that belong to the specified group

func (sdk mfSDK) GetSMTPNotifier(id, token string) (Notifier, error)
    GetSMTPNotifier - returns SMTP notifier data by id

func (sdk mfSDK) UpdateSMTPNotifier(notifier Notifier, notifierID, token string) error
    UpdateSMTPNotifier - updates existing SMTP notifier

func (sdk mfSDK) DeleteSMTPNotifiers(ids []string, token string) error
    DeleteSMTPNotifiers - removes existing SMTP notifiers

func (sdk mfSDK) CreateSMPPNotifiers(notifiers []Notifier, groupID, token string) ([]Notifier, error)
    CreateSMPPNotifiers - creates new SMPP notifiers in the specified group

func (sdk mfSDK) ListSMPPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error)
    ListSMPPNotifiersByGroup - lists SMPP notifiers that belong to the specified group

func (sdk mfSDK) SearchSMPPNotifiersByGroup(groupID string, pm PageMetadata, token string) (NotifiersPage, error)
    SearchSMPPNotifiersByGroup - searches SMPP notifiers that belong to the specified group

func (sdk mfSDK) GetSMPPNotifier(id, token string) (Notifier, error)
    GetSMPPNotifier - returns SMPP notifier data by id

func (sdk mfSDK) UpdateSMPPNotifier(notifier Notifier, notifierID, token string) error
    UpdateSMPPNotifier - updates existing SMPP notifier

func (sdk mfSDK) DeleteSMPPNotifiers(ids []string, token string) error
    DeleteSMPPNotifiers - removes existing SMPP notifiers

func (sdk mfSDK) ListEvents(pm PageMetadata, token string) (EventsPage, error)
    ListEvents - lists audit events of the platform

func (sdk mfSDK) ListEventsByOrg(orgID string, pm PageMetadata, token string) (EventsPage, error)
    ListEventsByOrg - lists audit events that belong to the specified organization

func (sdk mfSDK) ListEventsByGroup(groupID string, pm PageMetadata, token string) (EventsPage, error)
    ListEventsByGroup - lists audit events that belong to the specified group
    
func (sdk mfSDK) SendMessage(subtopic, msg string, key things.ThingKey) error
    SendMessage - sends a message authorized by the thing key

func (sdk mfSDK) ReadMessages(isAdmin bool, pm PageMetadata, keyType, token string) (map[string]any, error)
    ReadMessages - reads messages

func (sdk mfSDK) ValidateContentType(ct ContentType) error
    ValidateContentType - validate message content type. Available options are SenML JSON, custom JSON and custom binary (octet-stream).

func (sdk mfSDK) Health() (mainflux.HealthInfo, error)
    Health - things service health check

func (sdk mfSDK) IssueCert(thingID string, keyBits int, keyType, valid, token string) (Cert, error)
    IssueCert - issues a certificate for a thing required for mtls

func (sdk mfSDK) RemoveCert(id, token string) error
    RemoveCert - removes a certificate

func (sdk mfSDK) RevokeCert(serial, token string) error
    RevokeCert - revokes a certificate by its serial number

func (sdk mfSDK) Issue(d time.Duration, token string) (KeyRes, error)
    Issue - issues a new key, returning its token value alongside
	
func (sdk mfSDK) Revoke(id, token string) error
    Revoke - removes the key with the provided ID 
    
func (sdk mfSDK) RetrieveKey(id, token string) (retrieveKeyRes, error)
	RetrieveKey - retrieves data for the key identified by the provided ID

func (sdk mfSDK) ListAPIKeys(pm PageMetadata, token string) (KeysPage, error)
    ListAPIKeys - returns page of API keys issued by the user identified by the provided key

func (sdk mfSDK) Logout(token string) error
    Logout - terminates the session of the provided login key

func (sdk mfSDK) LogoutAll(token string) error
    LogoutAll - terminates all sessions of the user identified by the provided login key

func (sdk mfSDK) UpdateExternalThingKey(key, thingID, token string) error
    UpdateExternalThingKey - sets the external key of the thing identified by `thingID`

func (sdk mfSDK) ListThingsByOrg(orgID string, pm PageMetadata, token string) (ThingsPage, error)
    ListThingsByOrg - returns page of things that belong to the specified org

func (sdk mfSDK) SearchThings(pm PageMetadata, token string) (ThingsPage, error)
    SearchThings - returns page of things that match the provided criteria

func (sdk mfSDK) SearchThingsByProfile(profileID string, pm PageMetadata, token string) (ThingsPage, error)
    SearchThingsByProfile - returns page of matching things assigned to the specified profile

func (sdk mfSDK) SearchThingsByGroup(groupID string, pm PageMetadata, token string) (ThingsPage, error)
    SearchThingsByGroup - returns page of matching things that belong to the specified group

func (sdk mfSDK) SearchThingsByOrg(orgID string, pm PageMetadata, token string) (ThingsPage, error)
    SearchThingsByOrg - returns page of matching things that belong to the specified org

func (sdk mfSDK) UpdateThingGroupAndProfile(t Thing, thingID, token string) error
    UpdateThingGroupAndProfile - assigns the provided group and profile to the specified thing

func (sdk mfSDK) UpdateThingsMetadata(things []Thing, token string) error
    UpdateThingsMetadata - updates metadata of existing things

func (sdk mfSDK) DeleteExternalThingKey(thingID, token string) error
    DeleteExternalThingKey - removes the external key of the specified thing

func (sdk mfSDK) ListGroupsByOrg(orgID string, meta PageMetadata, token string) (GroupsPage, error)
    ListGroupsByOrg - returns a page of all Groups belonging to the specified Org

func (sdk mfSDK) SearchGroups(pm PageMetadata, token string) (GroupsPage, error)
    SearchGroups - returns page of groups that match the provided criteria

func (sdk mfSDK) SearchGroupsByOrg(orgID string, pm PageMetadata, token string) (GroupsPage, error)
    SearchGroupsByOrg - returns page of matching groups that belong to the specified org

func (sdk mfSDK) ListJSONMessages(pm JSONPageMetadata, token string, key things.ThingKey) (map[string]any, error)
    ListJSONMessages - lists JSON messages with filtering

func (sdk mfSDK) ListSenMLMessages(pm SenMLPageMetadata, token string, key things.ThingKey) (map[string]any, error)
    ListSenMLMessages - lists SenML messages with filtering

func (sdk mfSDK) DeleteJSONMessages(thingID, token string, pm JSONPageMetadata) error
    DeleteJSONMessages - deletes JSON messages by thing ID

func (sdk mfSDK) DeleteSenMLMessages(thingID, token string, pm SenMLPageMetadata) error
    DeleteSenMLMessages - deletes SenML messages by thing ID

func (sdk mfSDK) DeleteAllJSONMessages(token string, pm JSONPageMetadata) error
    DeleteAllJSONMessages - deletes all JSON messages (admin only)

func (sdk mfSDK) DeleteAllSenMLMessages(token string, pm SenMLPageMetadata) error
    DeleteAllSenMLMessages - deletes all SenML messages (admin only)

func (sdk mfSDK) ExportJSONMessages(token string, pm JSONPageMetadata, convert, timeFormat string) ([]byte, error)
    ExportJSONMessages - exports JSON messages

func (sdk mfSDK) ExportSenMLMessages(token string, pm SenMLPageMetadata, convert, timeFormat string) ([]byte, error)
    ExportSenMLMessages - exports SenML messages

func (sdk mfSDK) BackupMessages(token string) ([]byte, error)
    BackupMessages - backs up all messages (admin only)

func (sdk mfSDK) RestoreMessages(token string, data []byte) error
    RestoreMessages - restores messages from backup data (admin only)

func (sdk mfSDK) ViewCert(serial, token string) (Cert, error)
    ViewCert - retrieves a certificate by its serial number

func (sdk mfSDK) RenewCert(serial, token string) (Cert, error)
    RenewCert - renews a certificate by its serial number

func (sdk mfSDK) ListSerials(thingID string, offset, limit uint64, token string) (CertsPage, error)
    ListSerials - lists certificate serial numbers for a given thing

func (sdk mfSDK) CreateInvite(orgID string, om OrgMembership, token string) (Invite, error)
    CreateInvite - creates and sends a new Invite

func (sdk mfSDK) RevokeInvite(inviteID string, token string) error
    RevokeInvite - revokes a specific Invite

func (sdk mfSDK) InviteRespond(inviteID string, accept bool, token string) error
    InviteRespond - responds to a specific Invite either accepting or declining it

func (sdk mfSDK) GetInvite(inviteID string, token string) (Invite, error)
    GetInvite - retrieves a specific Invite

func (sdk mfSDK) ListInvitesByUser(userID string, userType string, pm PageMetadata, token string) (InvitesPage, error)
    ListInvitesByUser - retrieves a list of Invites either sent out by, or sent to the user identified by the specific userID

func (sdk mfSDK) ListInvitesByOrg(orgID string, pm PageMetadata, token string) (InvitesPage, error)
    ListInvitesByOrg - retrieves a list of Invites sent for the specified org

func (sdk mfSDK) ListWebhooksByThing(thingID, token string) (WebhooksPage, error)
    ListWebhooksByThing - lists webhooks by thing
```
