// Choosing what a channel of a device does: first the job, then the few questions it asks. The FMS says which jobs
// fit the channel and the active game, and turns the answers into bindings; this only draws them.

const JOB_GROUPS = [
  {id: "score", title: "Keep score"},
  {id: "match", title: "Run the match"},
  {id: "stop", title: "Stop robots"},
  {id: "show", title: "Show something"},
];

const DeviceJobs = {
  // The channel being set up: {device, channel, jobs, job, answers, error, saving, readings}, or null.
  form: null,
  onChange: function () {},

  isOpen: function (device, channel) {
    return this.form !== null && this.form.device === device && (channel === undefined || this.form.channel === channel);
  },

  url: function (device, channel, end) {
    return "/api/v1/devices/" + encodeURIComponent(device) + "/channels/" + encodeURIComponent(channel) + "/" + end;
  },

  // Starts choosing the job of a channel. installed is the job it has, if any.
  open: function (device, channel, installed) {
    return DevicePages.request("GET", this.url(device, channel, "jobs")).then(function (data) {
      const form = {device: device, channel: channel, jobs: data.jobs, job: null, answers: {}, error: "", readings: {}};
      DeviceJobs.form = form;
      const current = installed && data.jobs.find(function (job) { return job.id === installed.job; });
      if (current) {
        DeviceJobs.choose(current.id);
        form.answers = Object.assign({}, installed.answers);
      } else if (data.jobs.length === 1 || (data.jobs.length > 0 && data.jobs[0].suggested)) {
        DeviceJobs.choose(data.jobs[0].id);
      }
      DeviceJobs.onChange();
    });
  },

  close: function () {
    this.form = null;
    this.onChange();
  },

  job: function () {
    const form = this.form;
    return form.jobs.find(function (job) { return job.id === form.job; }) || null;
  },

  choose: function (id) {
    const form = this.form;
    form.job = id;
    form.error = "";
    form.answers = {};
    form.readings = {};
    const job = this.job();
    if (job !== null) {
      job.questions.forEach(function (question) {
        if (question.default !== undefined && question.default !== null) {
          form.answers[question.id] = question.default;
        }
      });
    }
  },

  // Whether a question is asked with the answers so far: some only follow from another answer.
  asked: function (job, question) {
    if (!question.onDemand) {
      return true;
    }
    const answers = this.form.answers;
    return job.questions.some(function (other) {
      return (other.options || []).some(function (option) {
        return option.id === String(answers[other.id]) && (option.needs || []).includes(question.id);
      });
    });
  },

  save: function () {
    const form = this.form;
    form.error = "";
    form.saving = true;
    this.onChange();
    return DevicePages.request("PUT", this.url(form.device, form.channel, "job"), {job: form.job, answers: form.answers})
      .then(function () {
        DeviceJobs.close();
        return true;
      }, function (error) {
        form.saving = false;
        form.error = error.message;
        DeviceJobs.onChange();
        return false;
      });
  },

  html: function () {
    const form = this.form;
    const e = DevicePages.escape;
    const job = this.job();
    let html = "<div class='job-editor'>";
    if (job === null) {
      if (form.jobs.length === 0) {
        html += "<p class='text-body-secondary'>Nothing in the active game can use this.</p>";
      }
      JOB_GROUPS.forEach(function (group) {
        const jobs = form.jobs.filter(function (candidate) { return candidate.group === group.id; });
        if (jobs.length === 0) {
          return;
        }
        html += "<h6 class='mt-3'>" + group.title + "</h6><div class='job-grid'>";
        jobs.forEach(function (candidate) {
          html += "<button type='button' class='job-choice' data-job-choose='" + e(candidate.id) + "'>" +
            "<i class='bi bi-" + e(candidate.icon) + "' aria-hidden='true'></i><span><b>" + e(candidate.title) +
            "</b>" + (candidate.suggested ? " <span class='badge text-bg-success'>Made for this</span>" : "") +
            "<small>" + e(candidate.about) + "</small></span></button>";
        });
        html += "</div>";
      });
      html += "<div class='mt-3'><button type='button' class='btn btn-secondary' data-job-cancel>Cancel</button></div>";
      return html + "</div>";
    }

    html += "<div class='d-flex align-items-center gap-2 mb-2'><i class='bi bi-" + e(job.icon) +
      " fs-4' aria-hidden='true'></i><div class='me-auto'><b>" + e(job.title) + "</b><div class='small " +
      "text-body-secondary'>" + e(job.about) + "</div></div>" + (form.jobs.length > 1 ?
      "<button type='button' class='btn btn-secondary btn-sm' data-job-choose=''>Something else</button>" : "") +
      "</div>";
    if (job.warning) {
      html += "<div class='alert alert-warning py-2'>" + e(job.warning) + "</div>";
    }
    job.questions.forEach(function (question) {
      if (DeviceJobs.asked(job, question)) {
        html += DeviceJobs.questionHtml(question);
      }
    });
    if (form.error) {
      html += "<div class='alert alert-danger py-2' role='alert'>" + e(form.error) + "</div>";
    }
    return html + "<div class='d-flex gap-2 mt-3'><button type='button' class='btn btn-primary' data-job-save" +
      (form.saving ? " disabled" : "") + ">Use this</button><button type='button' class='btn btn-secondary' " +
      "data-job-cancel>Cancel</button></div></div>";
  },

  questionHtml: function (question) {
    const e = DevicePages.escape;
    const form = this.form;
    const answer = form.answers[question.id];
    const name = "job-" + question.id;
    const label = e(question.label) + (question.optional ? " <span class='text-body-secondary'>(optional)</span>" : "");
    const help = question.help ? "<div class='form-text'>" + e(question.help) + "</div>" : "";
    const live = "<span class='live' data-live='" + e(form.device) + "|" + e(form.channel) + "'></span>";
    switch (question.kind) {
      case "choice": {
        const options = question.options || [];
        // A few short answers are buttons, which a finger hits more easily than a list.
        if (options.length <= 6 && !question.optional) {
          return "<fieldset class='mb-3'><legend class='form-label fs-6'>" + label + "</legend>" +
            "<div class='d-flex flex-wrap gap-2'>" + options.map(function (option, i) {
              return "<input type='radio' class='btn-check' name='" + e(name) + "' id='" + e(name) + "-" + i +
                "' data-job-answer='" + e(question.id) + "' value='" + e(option.id) + "'" +
                (String(answer) === option.id ? " checked" : "") + "><label class='btn btn-outline-secondary' for='" +
                e(name) + "-" + i + "'>" + e(option.name) + "</label>";
            }).join("") + "</div>" + help + "</fieldset>";
        }
        return "<div class='mb-3'><label class='form-label' for='" + e(name) + "'>" + label + "</label>" +
          "<select class='form-select' id='" + e(name) + "' data-job-answer='" + e(question.id) + "'>" +
          "<option value=''>" + (question.optional ? "None" : "Choose") + "</option>" +
          options.map(function (option) {
            return "<option value='" + e(option.id) + "'" + (String(answer) === option.id ? " selected" : "") + ">" +
              e(option.name) + "</option>";
          }).join("") + "</select>" + help + "</div>";
      }
      case "many":
        return "<fieldset class='mb-3'><legend class='form-label fs-6'>" + label + "</legend>" +
          "<div class='d-flex flex-wrap gap-2'>" + (question.options || []).map(function (option, i) {
            return "<input type='checkbox' class='btn-check' id='" + e(name) + "-" + i + "' data-job-many='" +
              e(question.id) + "' value='" + e(option.id) + "'" + ((answer || []).includes(option.id) ? " checked" :
              "") + "><label class='btn btn-outline-secondary' for='" + e(name) + "-" + i + "'>" + e(option.name) +
              "</label>";
          }).join("") + "</div>" + help + "</fieldset>";
      case "yes_no":
        return "<div class='form-check form-switch mb-3'><input type='checkbox' class='form-check-input' id='" +
          e(name) + "' data-job-yes='" + e(question.id) + "'" + (answer ? " checked" : "") + ">" +
          "<label class='form-check-label' for='" + e(name) + "'>" + label + "</label>" + help + "</div>";
      case "number":
        return "<div class='mb-3'><label class='form-label' for='" + e(name) + "'>" + label + "</label>" +
          "<div class='input-group job-number'><input type='number' step='any' class='form-control' id='" + e(name) +
          "' data-job-number='" + e(question.id) + "' value='" + e(answer) + "'>" + (question.id === "threshold" ?
          "<span class='input-group-text gap-1'>now " + live + "</span>" : "") + "</div>" + help + "</div>";
      case "calibrate":
        return this.calibrateHtml(question, live, help);
      default:
        return "<div class='mb-3'><label class='form-label' for='" + e(name) + "'>" + label + "</label>" +
          "<input type='text' class='form-control' id='" + e(name) + "' data-job-text='" + e(question.id) +
          "' value='" + e(answer) + "'>" + help + "</div>";
    }
  },

  // Two readings with known values give the scale and the offset.
  calibrateHtml: function (question, live, help) {
    const e = DevicePages.escape;
    const form = this.form;
    const readings = form.readings;
    const row = function (id, title, known) {
      return "<div class='d-flex align-items-center flex-wrap gap-2 mb-2'><span class='calibrate-title'>" + title +
        "</span><button type='button' class='btn btn-secondary btn-sm' data-job-reading='" + id + "'>Take a reading" +
        "</button><span class='num'>" + (readings[id] === undefined ? "none yet" : e(readings[id])) + "</span>" +
        known + "</div>";
    };
    const set = form.answers.scale !== undefined || form.answers.offset !== undefined;
    return "<fieldset class='mb-3 p-3 border rounded'><legend class='form-label fs-6'>" + e(question.label) +
      " <span class='text-body-secondary'>(optional)</span></legend><div class='mb-2'>Reading now: " + live + "</div>" +
      row("zero", "1. Nothing on it", "") +
      row("known", "2. Something you know", "<label class='d-flex align-items-center gap-2'>which is really " +
        "<input type='number' step='any' class='form-control form-control-sm job-known' data-job-known value='" +
        e(readings.value) + "'></label>") +
      "<div class='small'>" + (set ? "Calibrated: reading × " + e(DeviceJobs.round(form.answers.scale || 1)) + " + " +
      e(DeviceJobs.round(form.answers.offset || 0)) +
      " <button type='button' class='btn btn-link btn-sm p-0' data-job-uncalibrate>Forget</button>" :
      "The reading is used as it is.") + "</div>" + help + "</fieldset>";
  },

  round: function (value) {
    return Number(Number(value).toPrecision(6));
  },

  calibrate: function () {
    const readings = this.form.readings;
    const span = readings.known - readings.zero;
    if (readings.zero === undefined || readings.known === undefined || !(readings.value > 0 || readings.value < 0)) {
      return;
    }
    if (span === 0) {
      this.form.error = "Both readings are the same, so there is nothing to calibrate with.";
      return;
    }
    this.form.error = "";
    this.form.answers.scale = this.round(readings.value / span);
    this.form.answers.offset = this.round(-readings.zero * readings.value / span);
  },

  start: function () {
    const answer = function (attribute, read) {
      return function () {
        const id = $(this).attr(attribute);
        const value = read($(this));
        if (value === "" || value === null) {
          delete DeviceJobs.form.answers[id];
        } else {
          DeviceJobs.form.answers[id] = value;
        }
      };
    };
    const text = function (input) { return input.val(); };
    const number = function (input) { return input.val() === "" ? "" : Number(input.val()); };
    $(document).on("click", "[data-job-choose]", function () {
      DeviceJobs.choose($(this).attr("data-job-choose") || null);
      DeviceJobs.onChange();
    });
    $(document).on("click", "[data-job-cancel]", function () { DeviceJobs.close(); });
    $(document).on("click", "[data-job-save]", function () { DeviceJobs.save(); });
    $(document).on("change", "[data-job-answer]", function () {
      answer("data-job-answer", text).call(this);
      DeviceJobs.onChange();
    });
    $(document).on("change", "[data-job-yes]", answer("data-job-yes", function (input) {
      return input.prop("checked");
    }));
    $(document).on("input", "[data-job-number]", answer("data-job-number", number));
    $(document).on("input", "[data-job-text]", answer("data-job-text", text));
    $(document).on("change", "[data-job-many]", function () {
      const id = $(this).attr("data-job-many");
      DeviceJobs.form.answers[id] = $("[data-job-many='" + id + "']:checked").map(function () {
        return this.value;
      }).get();
    });
    $(document).on("click", "[data-job-reading]", function () {
      const form = DeviceJobs.form;
      const info = DevicePages.device(form.device);
      const input = info && info.inputs ? info.inputs[form.channel] : null;
      if (input && typeof input.value === "number") {
        form.readings[$(this).attr("data-job-reading")] = input.value;
        DeviceJobs.calibrate();
      } else {
        form.error = "It has not sent a reading yet.";
      }
      DeviceJobs.onChange();
    });
    $(document).on("change", "[data-job-known]", function () {
      DeviceJobs.form.readings.value = Number(this.value);
      DeviceJobs.calibrate();
      DeviceJobs.onChange();
    });
    $(document).on("click", "[data-job-uncalibrate]", function () {
      delete DeviceJobs.form.answers.scale;
      delete DeviceJobs.form.answers.offset;
      DeviceJobs.form.readings = {};
      DeviceJobs.onChange();
    });
  },
};
