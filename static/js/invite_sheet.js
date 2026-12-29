// The sheet of a team's invites: draws each QR code, and prints.

$(function () {
  $(".invite-qr").each(function () {
    const qr = qrcode(0, "M");
    qr.addData($(this).data("link"));
    qr.make();
    $(this).html(qr.createSvgTag({cellSize: 4, margin: 2, scalable: true}));
  });
  $("#printSheet").on("click", () => window.print());
});
