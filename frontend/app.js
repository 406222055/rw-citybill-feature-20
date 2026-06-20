const api = {
  overview: "/api/overview",
  orders: "/api/orders",
  settlements: "/api/settlements",
  auditLogs: "/api/audit-logs",
  attachments: "/api/attachments",
  attachmentUpload: "/api/attachments/upload",
  exportCsv: "/api/export",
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

const categoryText = {
  damage_proof: "货损凭证",
  signed_receipt: "签收回单",
  payment_proof: "付款凭证",
  other: "其他",
};

const categoryTagClass = {
  damage_proof: "cat-damage",
  signed_receipt: "cat-receipt",
  payment_proof: "cat-payment",
  other: "cat-other",
};

const money = (cent) => `¥${(cent / 100).toFixed(2)}`;

function fmtTime(value) {
  if (!value) return "-";
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

function fmtSize(bytes) {
  if (bytes < 1024) return bytes + " B";
  if (bytes < 1048576) return (bytes / 1024).toFixed(1) + " KB";
  return (bytes / 1048576).toFixed(1) + " MB";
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

let currentAttachOrderId = null;
let currentAttachSettlementId = null;
let attachmentCache = {};
let settlementAttachmentCache = {};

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
  preloadAttachments(orders);
  preloadSettlementAttachments(settlements);
}

async function preloadAttachments(orders) {
  attachmentCache = {};
  const promises = orders.map(async (order) => {
    try {
      const atts = await request(api.attachments + "?orderId=" + order.id);
      attachmentCache[order.id] = atts;
    } catch {
      attachmentCache[order.id] = [];
    }
  });
  await Promise.all(promises);
  renderOrders(document.querySelector("#orderRows")._orders || []);
}

async function preloadSettlementAttachments(settlements) {
  settlementAttachmentCache = {};
  const promises = settlements.map(async (s) => {
    try {
      const atts = await request(api.attachments + "?settlementId=" + s.id);
      settlementAttachmentCache[s.id] = atts;
    } catch {
      settlementAttachmentCache[s.id] = [];
    }
  });
  await Promise.all(promises);
  renderSettlements(document.querySelector("#settlementList")._settlements || []);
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
  document.querySelector("#orderRows")._orders = orders;
  document.querySelector("#orderCount").textContent = `${orders.length} 单`;
  document.querySelector("#orderRows").innerHTML = orders
    .map((order) => {
      const canSettle = order.status === "draft";
      const canPay = order.status === "settled";
      const canCancel = order.status === "draft" || order.status === "settled";
      const atts = attachmentCache[order.id] || [];
      const attBadges = atts.length > 0
        ? atts.reduce((acc, a) => { acc[a.category] = (acc[a.category] || 0) + 1; return acc; }, {})
        : {};
      const badgeHtml = Object.keys(attBadges).length > 0
        ? `<div class="att-badges">${Object.entries(attBadges).map(([cat, cnt]) =>
            `<span class="att-badge ${categoryTagClass[cat] || ""}">${categoryText[cat] || cat}×${cnt}</span>`
          ).join("")}</div>`
        : `<span class="att-badge att-none">无附件</span>`;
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
              <button class="ghost" onclick="openAttachModal('${order.id}', null)">附件(${atts.length})</button>
            </div>
            ${badgeHtml}
          </td>
        </tr>
      `;
    })
    .join("");
}

function renderSettlements(items) {
  document.querySelector("#settlementList")._settlements = items;
  document.querySelector("#settlementList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无结算单</p>`
      : items
          .map((item) => {
            const atts = settlementAttachmentCache[item.id] || [];
            const attBadges = atts.length > 0
              ? atts.reduce((acc, a) => { acc[a.category] = (acc[a.category] || 0) + 1; return acc; }, {})
              : {};
            const badgeHtml = Object.keys(attBadges).length > 0
              ? `<div class="att-badges">${Object.entries(attBadges).map(([cat, cnt]) =>
                  `<span class="att-badge ${categoryTagClass[cat] || ""}">${categoryText[cat] || cat}×${cnt}</span>`
                ).join("")}</div>`
              : `<span class="att-badge att-none">无附件</span>`;
            return `
            <div class="item">
              <div class="item-head">
                <span>${item.settlementNo}</span>
                <span>${money(item.receivableFee)}</span>
              </div>
              <p>${escapeHtml(item.customerName)} / ${item.orderNo}</p>
              <p>${item.status === "paid" ? "已收款" : "待收款"}，${fmtTime(item.createdAt)}</p>
              ${badgeHtml}
              <button class="ghost sm" onclick="openAttachModal(null, '${item.id}')">查看附件 (${atts.length})</button>
            </div>
          `;
          })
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

function openAttachModal(orderId, settlementId) {
  currentAttachOrderId = orderId;
  currentAttachSettlementId = settlementId;
  const title = orderId
    ? "订单附件管理"
    : "结算单附件管理";
  document.querySelector("#attachModalTitle").textContent = title;
  document.querySelector("#attachModal").style.display = "flex";
  loadAttachments();
}

function closeAttachModal() {
  document.querySelector("#attachModal").style.display = "none";
  currentAttachOrderId = null;
  currentAttachSettlementId = null;
}

async function loadAttachments() {
  const query = currentAttachOrderId
    ? "?orderId=" + currentAttachOrderId
    : "?settlementId=" + currentAttachSettlementId;
  try {
    const atts = await request(api.attachments + query);
    renderAttachmentList(atts);
  } catch (err) {
    document.querySelector("#attachMsg").textContent = err.message;
  }
}

function renderAttachmentList(attachments) {
  const container = document.querySelector("#attachList");
  if (attachments.length === 0) {
    container.innerHTML = `<p class="message">暂无附件</p>`;
    return;
  }
  container.innerHTML = attachments
    .map((att) => {
      const catLabel = categoryText[att.category] || att.category;
      const catClass = categoryTagClass[att.category] || "";
      const icon = att.fileType === "pdf" ? "📄" : "🖼️";
      const sourceBadges = [];
      if (att.source) {
        if (att.source.includes("order")) {
          sourceBadges.push('<span class="src-badge src-order">订单附件</span>');
        }
        if (att.source.includes("settlement")) {
          sourceBadges.push('<span class="src-badge src-settlement">结算单附件</span>');
        }
      }
      return `
        <div class="att-item">
          <div class="att-info">
            <span class="att-icon">${icon}</span>
            <div class="att-detail">
              <strong>${escapeHtml(att.fileName)}</strong>
              <div class="att-meta">
                <span class="att-badge ${catClass}">${catLabel}</span>
                ${sourceBadges.join("")}
                <span>${fmtSize(att.fileSize)}</span>
                <span>${fmtTime(att.createdAt)}</span>
              </div>
            </div>
          </div>
          <div class="att-actions">
            <button class="ghost sm" onclick="previewAttachment('${att.id}', '${escapeHtml(att.fileName)}', '${att.fileType}')">预览</button>
            <a class="ghost sm" href="/api/attachments/${att.id}/download" download>下载</a>
            <button class="warn sm" onclick="deleteAttachment('${att.id}')">删除</button>
          </div>
        </div>
      `;
    })
    .join("");
}

async function deleteAttachment(id) {
  if (!window.confirm("确认删除该附件？删除后仍保留记录。")) return;
  try {
    await request(`/api/attachments/${id}`, { method: "DELETE" });
    document.querySelector("#attachMsg").textContent = "附件已删除";
    await loadAttachments();
    await loadAll();
  } catch (err) {
    document.querySelector("#attachMsg").textContent = err.message;
  }
}

function previewAttachment(id, fileName, fileType) {
  document.querySelector("#previewTitle").textContent = fileName;
  const body = document.querySelector("#previewBody");
  if (fileType === "image") {
    body.innerHTML = `<img src="/api/attachments/${id}/download" alt="${escapeHtml(fileName)}" class="preview-img" />`;
  } else {
    body.innerHTML = `<iframe src="/api/attachments/${id}/download" class="preview-iframe"></iframe>`;
  }
  document.querySelector("#previewModal").style.display = "flex";
}

function closePreviewModal() {
  document.querySelector("#previewModal").style.display = "none";
  document.querySelector("#previewBody").innerHTML = "";
}

document.querySelector("#attachUploadForm").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = event.currentTarget;
  const formData = new FormData(form);
  const payload = new FormData();
  payload.append("file", formData.get("file"));
  payload.append("category", formData.get("category"));
  if (currentAttachOrderId) payload.append("orderId", currentAttachOrderId);
  if (currentAttachSettlementId) payload.append("settlementId", currentAttachSettlementId);

  const msg = document.querySelector("#attachMsg");
  try {
    const res = await fetch(api.attachmentUpload, {
      method: "POST",
      body: payload,
    });
    const data = await res.json();
    if (!res.ok) {
      throw new Error(data.error || "上传失败");
    }
    msg.textContent = "附件上传成功";
    form.reset();
    await loadAttachments();
    await loadAll();
  } catch (err) {
    msg.textContent = err.message;
  }
});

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

document.querySelectorAll(".modal-overlay").forEach((overlay) => {
  overlay.addEventListener("click", (e) => {
    if (e.target === overlay) {
      overlay.style.display = "none";
    }
  });
});

loadAll().catch((err) => {
  document.querySelector("#formMsg").textContent = err.message;
});
