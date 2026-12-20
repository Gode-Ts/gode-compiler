CREATE TYPE public."OrderStatus" AS ENUM (
    'PENDING',
    'PAID',
    'CANCELLED'
);
CREATE TABLE public."Customer" (
    id text NOT NULL,
    "tenantId" text NOT NULL,
    email text NOT NULL,
    name text,
    tags text[] DEFAULT ARRAY[]::text[],
    profile jsonb,
    active boolean DEFAULT true NOT NULL,
    score double precision DEFAULT 0 NOT NULL,
    visits integer DEFAULT 0 NOT NULL,
    "createdAt" timestamp(3) without time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    "updatedAt" timestamp(3) without time zone NOT NULL
);
CREATE TABLE public."Order" (
    id text NOT NULL,
    "tenantId" text NOT NULL,
    number integer NOT NULL,
    "customerId" text NOT NULL,
    status public."OrderStatus" DEFAULT 'PENDING'::public."OrderStatus" NOT NULL,
    total numeric(12,2) NOT NULL,
    note text,
    "placedAt" timestamp(3) with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    "dueOn" date,
    "updatedAt" timestamp(3) without time zone NOT NULL
);
CREATE TABLE public."OrderLine" (
    id integer NOT NULL,
    "orderId" text NOT NULL,
    sku text NOT NULL,
    quantity integer NOT NULL,
    price double precision NOT NULL
);
CREATE SEQUENCE public."OrderLine_id_seq"
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;
ALTER SEQUENCE public."OrderLine_id_seq" OWNED BY public."OrderLine".id;
CREATE SEQUENCE public."Order_number_seq"
    AS integer
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;
ALTER SEQUENCE public."Order_number_seq" OWNED BY public."Order".number;
ALTER TABLE ONLY public."Order" ALTER COLUMN number SET DEFAULT nextval('public."Order_number_seq"'::regclass);
ALTER TABLE ONLY public."OrderLine" ALTER COLUMN id SET DEFAULT nextval('public."OrderLine_id_seq"'::regclass);
ALTER TABLE ONLY public."Customer"
    ADD CONSTRAINT "Customer_pkey" PRIMARY KEY (id);
ALTER TABLE ONLY public."OrderLine"
    ADD CONSTRAINT "OrderLine_pkey" PRIMARY KEY (id);
ALTER TABLE ONLY public."Order"
    ADD CONSTRAINT "Order_pkey" PRIMARY KEY (id);
CREATE INDEX "Customer_tenantId_createdAt_idx" ON public."Customer" USING btree ("tenantId", "createdAt");
CREATE UNIQUE INDEX "Customer_tenantId_email_key" ON public."Customer" USING btree ("tenantId", email);
CREATE UNIQUE INDEX "OrderLine_orderId_sku_key" ON public."OrderLine" USING btree ("orderId", sku);
CREATE UNIQUE INDEX "Order_tenantId_number_key" ON public."Order" USING btree ("tenantId", number);
ALTER TABLE ONLY public."OrderLine"
    ADD CONSTRAINT "OrderLine_orderId_fkey" FOREIGN KEY ("orderId") REFERENCES public."Order"(id) ON UPDATE CASCADE ON DELETE CASCADE;
ALTER TABLE ONLY public."Order"
    ADD CONSTRAINT "Order_customerId_fkey" FOREIGN KEY ("customerId") REFERENCES public."Customer"(id) ON UPDATE CASCADE ON DELETE CASCADE;
