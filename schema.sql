CREATE TABLE logistics_orders (
  id VARCHAR(32) PRIMARY KEY,
  order_no VARCHAR(32) NOT NULL UNIQUE,
  customer_name VARCHAR(100) NOT NULL,
  origin VARCHAR(160) NOT NULL,
  destination VARCHAR(160) NOT NULL,
  vehicle_type VARCHAR(20) NOT NULL,
  distance_km DECIMAL(10,2) NOT NULL,
  weight_kg DECIMAL(10,2) NOT NULL,
  urgent BOOLEAN NOT NULL DEFAULT FALSE,
  base_fee INT NOT NULL,
  distance_fee INT NOT NULL,
  weight_fee INT NOT NULL,
  urgent_fee INT NOT NULL,
  total_fee INT NOT NULL,
  status VARCHAR(20) NOT NULL,
  settlement_id VARCHAR(32),
  remark VARCHAR(500),
  settlement_remark VARCHAR(500),
  payment_method VARCHAR(40),
  created_at TIMESTAMP NOT NULL,
  settled_at TIMESTAMP NULL,
  paid_at TIMESTAMP NULL,
  cancelled_at TIMESTAMP NULL,
  CONSTRAINT chk_logistics_orders_status CHECK (status IN ('draft', 'settled', 'paid', 'cancelled'))
);

CREATE INDEX idx_logistics_orders_status ON logistics_orders(status);
CREATE INDEX idx_logistics_orders_customer ON logistics_orders(customer_name);
CREATE INDEX idx_logistics_orders_created_at ON logistics_orders(created_at);

CREATE TABLE settlements (
  id VARCHAR(32) PRIMARY KEY,
  settlement_no VARCHAR(32) NOT NULL UNIQUE,
  order_id VARCHAR(32) NOT NULL,
  order_no VARCHAR(32) NOT NULL,
  customer_name VARCHAR(100) NOT NULL,
  receivable_fee INT NOT NULL,
  status VARCHAR(20) NOT NULL,
  payment_method VARCHAR(40),
  remark VARCHAR(500),
  created_at TIMESTAMP NOT NULL,
  paid_at TIMESTAMP NULL,
  CONSTRAINT fk_settlements_order FOREIGN KEY (order_id) REFERENCES logistics_orders(id),
  CONSTRAINT chk_settlements_status CHECK (status IN ('unpaid', 'paid'))
);

CREATE INDEX idx_settlements_order_id ON settlements(order_id);
CREATE INDEX idx_settlements_status ON settlements(status);

CREATE TABLE audit_logs (
  id VARCHAR(32) PRIMARY KEY,
  order_id VARCHAR(32) NOT NULL,
  action VARCHAR(40) NOT NULL,
  message VARCHAR(500) NOT NULL,
  created_at TIMESTAMP NOT NULL,
  CONSTRAINT fk_audit_logs_order FOREIGN KEY (order_id) REFERENCES logistics_orders(id)
);

CREATE INDEX idx_audit_logs_order_id ON audit_logs(order_id);
CREATE INDEX idx_audit_logs_created_at ON audit_logs(created_at);

CREATE TABLE attachments (
  id VARCHAR(32) PRIMARY KEY,
  file_name VARCHAR(255) NOT NULL,
  file_path VARCHAR(500) NOT NULL,
  file_size BIGINT NOT NULL,
  file_type VARCHAR(10) NOT NULL,
  file_hash VARCHAR(64) NOT NULL,
  category VARCHAR(30) NOT NULL,
  order_id VARCHAR(32),
  settlement_id VARCHAR(32),
  created_at TIMESTAMP NOT NULL,
  deleted_at TIMESTAMP NULL,
  CONSTRAINT chk_attachments_category CHECK (category IN ('damage_proof', 'signed_receipt', 'payment_proof', 'other')),
  CONSTRAINT chk_attachments_file_type CHECK (file_type IN ('image', 'pdf')),
  CONSTRAINT fk_attachments_order FOREIGN KEY (order_id) REFERENCES logistics_orders(id),
  CONSTRAINT fk_attachments_settlement FOREIGN KEY (settlement_id) REFERENCES settlements(id)
);

CREATE INDEX idx_attachments_order_id ON attachments(order_id);
CREATE INDEX idx_attachments_settlement_id ON attachments(settlement_id);
CREATE INDEX idx_attachments_category ON attachments(category);
CREATE INDEX idx_attachments_file_hash ON attachments(file_hash);

CREATE TABLE attachment_deletion_logs (
  id VARCHAR(32) PRIMARY KEY,
  attachment_id VARCHAR(32) NOT NULL,
  file_name VARCHAR(255) NOT NULL,
  category VARCHAR(30) NOT NULL,
  order_id VARCHAR(32),
  settlement_id VARCHAR(32),
  deleted_at TIMESTAMP NOT NULL,
  CONSTRAINT fk_deletion_logs_attachment FOREIGN KEY (attachment_id) REFERENCES attachments(id)
);

CREATE INDEX idx_deletion_logs_attachment_id ON attachment_deletion_logs(attachment_id);

INSERT INTO logistics_orders (
  id, order_no, customer_name, origin, destination, vehicle_type,
  distance_km, weight_kg, urgent, base_fee, distance_fee, weight_fee,
  urgent_fee, total_fee, status, remark, created_at
) VALUES
('ord_seed_001', 'ORD-20260619-001', '星河便利店', '成都高新区仓', '天府三街门店', 'van',
 18.40, 320.00, FALSE, 2800, 7728, 1760, 0, 12288, 'draft', '初始化演示订单', CURRENT_TIMESTAMP),
('ord_seed_002', 'ORD-20260619-002', '锦城生鲜', '龙泉分拨中心', '春熙路前置仓', 'truck',
 31.20, 860.00, TRUE, 4600, 13104, 6080, 4281, 28065, 'draft', '初始化演示订单', CURRENT_TIMESTAMP);
