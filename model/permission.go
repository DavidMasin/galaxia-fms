// What a login may do: a role gives a set of permissions, and an admin can add single ones to one account.

package model

import "slices"

// Permission is one thing an account may do.
type Permission string

const (
	PermView       Permission = "view"        // Every page and API read that shows the event.
	PermRunMatches Permission = "run_matches" // Load, start, commit and discard matches; timeouts.
	PermPractice   Permission = "practice"    // Prepare, start and end runs of driver practice; part of running matches.
	PermStop       Permission = "stop"        // Stop any robot.
	PermStopOwn    Permission = "stop_own"    // Stop the robot of the account's own team.
	PermScore      Permission = "score"       // The scoring panels.
	PermReferee    Permission = "referee"     // The referee panel: fouls and cards.
	PermReview     Permission = "review"      // Correct the results of played matches.
	PermQueue      Permission = "queue"       // Run the practice queue.
	PermQueueOwn   Permission = "queue_own"   // Put the account's own team in the practice queue.
	PermDisplays   Permission = "displays"    // Choose what the audience and other displays show.
	PermDevices    Permission = "devices"     // Add, test and set up field devices.
	PermLighting   Permission = "lighting"    // The field's lights.
	PermFieldMode  Permission = "field_mode"  // Switch the field between its modes in the field app.
	PermNetwork    Permission = "network"     // Reach the field's computers and devices over the network.
	PermRobot      Permission = "robot"       // Reach the robot over the network; a team account only its own.
	PermRobotCode  Permission = "robot_code"  // Log in to the robot's computer and put code on it.
	PermLetIn      Permission = "let_in"      // Let a computer in to the robot; never a team account.
	PermInternet   Permission = "internet"    // Use the internet through the field.
	PermShare      Permission = "share"       // Use the field's shared folder.
	PermSettings   Permission = "settings"    // Everything on Setup that is not named here.
	PermAccounts   Permission = "accounts"    // Accounts, invites, API tokens and the activity log.
)

// PermissionInfo describes a permission to people.
type PermissionInfo struct {
	Id   Permission `json:"id"`
	Name string     `json:"name"`
}

// Permissions lists every permission.
var Permissions = []PermissionInfo{
	{PermView, "Watch matches, scores and teams"},
	{PermRunMatches, "Run matches"},
	{PermPractice, "Run driver practice"},
	{PermStop, "Stop robots"},
	{PermStopOwn, "Stop their own robot"},
	{PermScore, "Score matches"},
	{PermReferee, "Call fouls and cards"},
	{PermReview, "Correct results"},
	{PermQueue, "Run the practice queue"},
	{PermQueueOwn, "Join the practice queue"},
	{PermDisplays, "Control the displays"},
	{PermDevices, "Add and test field devices"},
	{PermLighting, "Control the field lights"},
	{PermFieldMode, "Switch the field's mode"},
	{PermNetwork, "Reach the field's computers"},
	{PermRobot, "Reach the robot"},
	{PermRobotCode, "Put code on the robot"},
	{PermLetIn, "Let computers in to the robot"},
	{PermInternet, "Use the internet"},
	{PermShare, "Use the shared folder"},
	{PermSettings, "Change the field's settings"},
	{PermAccounts, "Manage accounts"},
}

// Asked reports whether anything asks an account for the permission. The internet, the shared folder and the field's
// computers go by the device, and everybody may join the practice queue: a tick for them would do nothing.
func (permission Permission) Asked() bool {
	return !slices.Contains([]Permission{PermShare, PermInternet, PermNetwork, PermQueueOwn}, permission)
}

// MayPractise are the permissions of which one is enough to run driver practice.
var MayPractise = []Permission{PermRunMatches, PermPractice}

// RoleInfo describes a role to people, with the permissions that come with it.
type RoleInfo struct {
	Id          Role         `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Permissions []Permission `json:"permissions"`
}

var roleInfos = []RoleInfo{
	{RoleAdmin, "Admin", "Everything, including accounts and settings.", allPermissions()},
	{
		RoleMentor, "Mentor", "Runs the evening: lets computers in to the robot, and runs practice, matches and devices.",
		[]Permission{
			PermView, PermRunMatches, PermPractice, PermStop, PermQueue, PermQueueOwn, PermDisplays, PermDevices,
			PermLighting, PermFieldMode, PermNetwork, PermRobot, PermRobotCode, PermLetIn, PermInternet, PermShare,
		},
	},
	{
		RoleProgrammer, "Programmer", "Puts code on the robot, tries field devices with it, and runs driver practice.",
		[]Permission{
			PermView, PermPractice, PermStop, PermQueueOwn, PermNetwork, PermRobot, PermRobotCode,
			PermInternet, PermShare,
		},
	},
	{
		RoleDriver, "Driver", "Runs driver practice, and sees the robot's data and recordings.",
		[]Permission{PermView, PermPractice, PermStop, PermQueueOwn, PermRobot, PermInternet},
	},
	{
		RoleOperator, "Field operator", "Runs matches, the practice queue and the displays.",
		[]Permission{
			PermView, PermRunMatches, PermPractice, PermStop, PermQueue, PermQueueOwn, PermDisplays, PermNetwork, PermInternet,
		},
	},
	{
		RoleTechnician, "Field technician", "Sets up devices and lights, and switches the field's mode.",
		[]Permission{
			PermView, PermStop, PermDevices, PermLighting, PermFieldMode, PermNetwork, PermRobot, PermInternet,
			PermShare,
		},
	},
	{
		RoleScorer, "Scorer", "Scores matches and corrects results.",
		[]Permission{PermView, PermScore, PermReview, PermStop, PermInternet},
	},
	{
		RoleReferee, "Referee", "Calls fouls and cards.",
		[]Permission{PermView, PermReferee, PermStop, PermInternet},
	},
	{
		RoleTeam, "Team", "Joins the practice queue, and reaches and stops its own robot.",
		[]Permission{PermView, PermQueueOwn, PermStopOwn, PermRobot, PermInternet},
	},
	{RoleReadOnly, "Viewer", "Watches, and changes nothing.", []Permission{PermView, PermInternet}},
}

func allPermissions() []Permission {
	all := make([]Permission, len(Permissions))
	for i, permission := range Permissions {
		all[i] = permission.Id
	}
	return all
}

// RoleInfos lists every role with its description.
func RoleInfos() []RoleInfo {
	return slices.Clone(roleInfos)
}

// Info describes the role. A role this version does not know may only watch.
func (role Role) Info() RoleInfo {
	for _, info := range roleInfos {
		if info.Id == role {
			return info
		}
	}
	return RoleInfo{Id: role, Name: string(role), Permissions: []Permission{PermView}}
}

// Can reports whether the role comes with the permission.
func (role Role) Can(permission Permission) bool {
	return slices.Contains(role.Info().Permissions, permission)
}

// RolesWith lists the roles that come with the permission, most powerful first.
func RolesWith(permission Permission) []Role {
	var roles []Role
	for _, role := range Roles {
		if role.Can(permission) {
			roles = append(roles, role)
		}
	}
	return roles
}

// Valid reports whether this version knows the permission.
func (permission Permission) Valid() bool {
	return slices.Contains(allPermissions(), permission)
}
