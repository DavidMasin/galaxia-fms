// The Accounts page: draws the QR codes and says what the chosen role can do.

$(function () {
  $(".qr-code").each(function () {
    const qr = qrcode(0, "M");
    qr.addData($(this).data("link"));
    qr.make();
    $(this).css({width: "13rem", maxWidth: "100%"}).html(qr.createSvgTag({cellSize: 4, margin: 2, scalable: true}));
  });

  // New accounts, invites and tokens start with the least, not with an admin.
  $(".role-select").val("read-only");
  const describe = function () {
    $(".role-description").each(function () {
      $(this).text($("#" + $(this).data("for") + " option:selected").attr("title"));
    });
  };
  $(".role-select").on("change", describe);
  describe();

  // An invite for one evening: it only fills the form in, so it can be changed before it is made.
  $(".invite-preset").on("click", function () {
    $("#inviteRole").val($(this).data("role")).trigger("change");
    $("#inviteUses").val($(this).data("people"));
    $("#inviteHours").val("24");
    $("#inviteEnds").val("tonight");
    if ($(this).data("role") === "team") {
      $("#inviteTeam").trigger("focus");
    } else {
      $("#inviteTeam").val("");
    }
  });

  $("#copyToken").on("click", function () {
    const input = document.getElementById("newToken");
    input.select();
    const done = function () {
      $("#copyToken").html('<i class="bi bi-check2"></i> Copied');
    };
    if (navigator.clipboard) {
      navigator.clipboard.writeText(input.value).then(done);
    } else {
      document.execCommand("copy");
      done();
    }
  });
});
