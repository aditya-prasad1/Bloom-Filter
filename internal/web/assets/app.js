const form = document.querySelector("#value-form");
const valueInput = document.querySelector("#value");
const message = document.querySelector("#message");
const removeButton = document.querySelector("#remove-button");

async function request(path, options = {}) {
  const response = await fetch(path, options);
  const body = await response.json();
  if (!response.ok) {
    throw new Error(body.error || `Request failed (${response.status})`);
  }
  return body;
}

async function refreshStats() {
  const stats = await request("/api/stats");
  document.querySelector("#filter-kind").textContent = stats.filterKind;
  document.querySelector("#inserted-count").textContent = stats.insertedCount;
  document.querySelector("#position-count").textContent = stats.positionCount.toLocaleString();
  document.querySelector("#hash-count").textContent = stats.hashFunctions;
  document.querySelector("#estimated-fpr").textContent =
    `${(stats.estimatedFalsePositiveRate * 100).toFixed(2)}%`;
  document.querySelector("#unique-value-count").textContent = stats.uniqueValueCount;
  const elementList = document.querySelector("#element-list");
  elementList.replaceChildren();
  if (stats.elements.length === 0) {
    const empty = document.createElement("li");
    empty.className = "empty";
    empty.textContent = "No values added yet.";
    elementList.append(empty);
  } else {
    for (const element of stats.elements) {
      const item = document.createElement("li");
      const value = document.createElement("span");
      value.textContent = element.value;
      item.append(value);
      if (element.insertions > 1) {
        const count = document.createElement("span");
        count.className = "value-count";
        count.textContent = `${element.insertions} insertions`;
        item.append(count);
      }
      elementList.append(item);
    }
  }
  removeButton.hidden = stats.filterKind !== "counting";
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  const action = event.submitter ? event.submitter.value : "check";
  const value = valueInput.value;
  if (value.trim() === "") {
    message.textContent = "Enter a non-empty value.";
    valueInput.focus();
    return;
  }

  const buttons = form.querySelectorAll("button");
  buttons.forEach((button) => {
    button.disabled = true;
  });
  try {
    if (action === "insert") {
      await request("/api/insert", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ value }),
      });
      message.textContent = "Value inserted.";
    } else if (action === "remove") {
      const result = await request("/api/remove", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ value }),
      });
      message.textContent = result.removed
        ? "Value removed. Only remove values you know were inserted."
        : "Value was not found to remove.";
    } else {
      const result = await request("/api/check", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ value }),
      });
      message.textContent = result.message;
    }
    await refreshStats();
  } catch (error) {
    message.textContent = error.message;
  } finally {
    buttons.forEach((button) => {
      button.disabled = false;
    });
  }
});

refreshStats().catch((error) => {
  message.textContent = error.message;
});
