package robotcheck

import (
	"github.com/DavidMasin/galaxia-fms/robotdata"
	"github.com/stretchr/testify/assert"
	"testing"
	"time"
)

func TestAProgramThatSaysNothingOfItsOwn(t *testing.T) {
	// All that a program with DogLog 2027.6.0 says before the team wrote one line of logging.
	names := []string{"/Robot/ProgramStartTime", "/Robot/WPILibVersion", "/DriverStation/ControlWord", "/DriverStation/.type",
		"/Telemetry/DogLog/Options", "/Telemetry/DataLogManager/infos", "/Telemetry/Alerts/errors", "/Telemetry/Metadata/SerialNumber",
		"/Telemetry/RadioStatus/Connected", "/Telemetry/DriverStation/errors", "/.schema/struct:Pose2d", "/sys/battery",
		"/Galaxia/Code/GitSHA", "/Tunables/Arm/kP"}
	values := []robotdata.ValueNow{}
	for _, name := range names {
		values = append(values, robotdata.ValueNow{Name: name})
	}
	result := withValues(Judge(well(), time.Now()), values)
	assert.Equal(t, Ok, result.State, "it is nothing to stay off the field for")
	assert.Equal(t, "Nothing wrong was found. 1 thing is not known.", result.Words)
	if assert.Len(t, result.NotKnown, 1) {
		assert.Equal(t, "values", result.NotKnown[0].Id)
		assert.Contains(t, result.NotKnown[0].Fix, "docs/programming.md")
	}

	for _, own := range []string{"/Telemetry/Arm/Angle", "/Robot/Arm/Angle", "/SmartDashboard/Speed", "Shooter/Speed"} {
		result = withValues(Judge(well(), time.Now()), append(values, robotdata.ValueNow{Name: own}))
		assert.Empty(t, result.NotKnown, own)
	}
}
