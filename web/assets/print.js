/* The print button on a letter page. Kept as a file: the page's policy allows no inline script. */
(function () {
  "use strict";
  var b = document.querySelector("[data-print]");
  if (b) b.addEventListener("click", function () { window.print(); });
})();
