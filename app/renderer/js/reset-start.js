(() => {
  const retry = document.querySelector("button");
  const status = document.querySelector('[role="status"]');
  const finish = async () => {
    retry.hidden = true;
    try {
      localStorage.clear();
      sessionStorage.clear();
      const result = await window.api.app.finishReset();
      if (result?.ok !== true) throw new Error(result?.error?.message || "Could not finish resetting Fistbump.");
      location.replace("index.html");
    } catch (err) {
      status.textContent = err.message || "Could not clear local preferences and history.";
      retry.hidden = false;
    }
  };
  retry.addEventListener("click", finish);
  finish();
})();
