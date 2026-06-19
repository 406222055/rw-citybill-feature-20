const api = {
  overview: "/api/overview",
  orders: "/api/orders",
  settlements: "/api/settlements",
  auditLogs: "/api/audit-logs",
};

const stateText = {
  draft: "待结算",
  settled: "待收款",
  paid: "已收款",
  cancelled: "已取消",
};

const vehicleText = {
  bike: "电动车",
  van: "面包车",
  truck: "厢货",
};

const money = (cent) => `¥${(cent / 100).toFixed(2)}`;

function fmtTime(value) {
  if (!value) return "-";
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

async function request(url, options = {}) {
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json();
  if (!res.ok) {
    throw new Error(data.error || "请求失败");
  }
  return data;
}

async function loadAll() {
  const [overview, orders, settlements, logs] = await Promise.all([
    request(api.overview),
    request(api.orders),
    request(api.settlements),
    request(api.auditLogs),
  ]);
  renderStats(overview);
  renderOrders(orders);
  renderSettlements(settlements);
  renderAuditLogs(logs);
}

function renderStats(data) {
  const items = [
    ["订单总数", data.totalOrders],
    ["待结应收", money(data.receivableFee)],
    ["已收金额", money(data.paidFee)],
    ["待收订单", data.settledOrders],
  ];
  document.querySelector("#stats").innerHTML = items
    .map(([label, value]) => `<div class="stat"><span>${label}</span><strong>${value}</strong></div>`)
    .join("");
}

function renderOrders(orders) {
  document.querySelector("#orderCount").textContent = `${orders.length} 单`;
  document.querySelector("#orderRows").innerHTML = orders
    .map((order) => {
      const canSettle = order.status === "draft";
      const canPay = order.status === "settled";
      const canCancel = order.status === "draft" || order.status === "settled";
      return `
        <tr>
          <td>
            <strong>${order.orderNo}</strong>
            <div class="route">${fmtTime(order.createdAt)}</div>
          </td>
          <td>
            ${escapeHtml(order.customerName)}
            <div class="route">${vehicleText[order.vehicleType] || order.vehicleType}${order.urgent ? " / 加急" : ""}</div>
          </td>
          <td>
            ${escapeHtml(order.origin)}
            <div class="route">到 ${escapeHtml(order.destination)}，${order.distanceKm} km，${order.weightKg} kg</div>
          </td>
          <td>
            <div class="fee">${money(order.totalFee)}</div>
            <div class="route">基础 ${money(order.baseFee)} / 里程 ${money(order.distanceFee)} / 重量 ${money(order.weightFee)}</div>
          </td>
          <td><span class="tag ${order.status}">${stateText[order.status]}</span></td>
          <td>
            <div class="actions">
              ${canSettle ? `<button onclick="settleOrder('${order.id}')">生成结算单</button>` : ""}
              ${canPay ? `<button class="secondary" onclick="payOrder('${order.id}')">确认收款</button>` : ""}
              ${canCancel ? `<button class="warn" onclick="cancelOrder('${order.id}')">取消</button>` : ""}
            </div>
          </td>
        </tr>
      `;
    })
    .join("");
}

function renderSettlements(items) {
  document.querySelector("#settlementList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无结算单</p>`
      : items
          .map(
            (item) => `
            <div class="item">
              <div class="item-head">
                <span>${item.settlementNo}</span>
                <span>${money(item.receivableFee)}</span>
              </div>
              <p>${escapeHtml(item.customerName)} / ${item.orderNo}</p>
              <p>${item.status === "paid" ? "已收款" : "待收款"}，${fmtTime(item.createdAt)}</p>
            </div>
          `,
          )
          .join("");
}

function renderAuditLogs(items) {
  document.querySelector("#auditList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无记录</p>`
      : items
          .slice(0, 20)
          .map(
            (item) => `
            <div class="item">
              <div class="item-head">
                <span>${escapeHtml(item.action)}</span>
                <span>${fmtTime(item.createdAt)}</span>
              </div>
              <p>${escapeHtml(item.message)}</p>
            </div>
          `,
          )
          .join("");
}

async function settleOrder(id) {
  await runAction(() =>
    request(`/api/orders/${id}/settle`, {
      method: "POST",
      body: JSON.stringify({ remark: "前端确认生成结算单" }),
    }),
  );
}

async function payOrder(id) {
  const paymentMethod = window.prompt("请输入收款方式", "bank");
  if (!paymentMethod) return;
  await runAction(() =>
    request(`/api/orders/${id}/pay`, {
      method: "POST",
      body: JSON.stringify({ paymentMethod }),
    }),
  );
}

async function cancelOrder(id) {
  if (!window.confirm("确认取消该订单？")) return;
  await runAction(() => request(`/api/orders/${id}/cancel`, { method: "POST" }));
}

async function runAction(action) {
  try {
    await action();
    await loadAll();
  } catch (err) {
    alert(err.message);
  }
}

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

document.querySelector("#refreshBtn").addEventListener("click", loadAll);

document.querySelector("#orderForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  const formData = new FormData(form);
  const payload = {
    customerName: formData.get("customerName"),
    origin: formData.get("origin"),
    destination: formData.get("destination"),
    vehicleType: formData.get("vehicleType"),
    distanceKm: Number(formData.get("distanceKm")),
    weightKg: Number(formData.get("weightKg")),
    urgent: formData.get("urgent") === "on",
    remark: formData.get("remark"),
  };
  const msg = document.querySelector("#formMsg");
  try {
    await request(api.orders, { method: "POST", body: JSON.stringify(payload) });
    form.reset();
    form.vehicleType.value = "van";
    form.distanceKm.value = "12";
    form.weightKg.value = "180";
    msg.textContent = "订单已创建，费用已计算。";
    await loadAll();
  } catch (err) {
    msg.textContent = err.message;
  }
});

loadAll().catch((err) => {
  document.querySelector("#formMsg").textContent = err.message;
});
