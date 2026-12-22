import { create } from "@bufbuild/protobuf";
import { createClient } from "@connectrpc/connect";
import { createGrpcWebTransport } from "@connectrpc/connect-web";

import {
  DNSService,
  type Bookmark as ProtoBookmark,
  type FQDN,
  ListFQDNsRequestSchema,
  type OriginResourceRef,
} from "@/gen/sreportal/v1/dns_pb";
import type { Bookmark, Fqdn, OriginRef, SyncStatus } from "../domain/dns.types";

const transport = createGrpcWebTransport({ baseUrl: window.location.origin });
const client = createClient(DNSService, transport);

function toDomainOriginRef(ref: OriginResourceRef): OriginRef {
  return { kind: ref.kind, namespace: ref.namespace, name: ref.name };
}

function toDomainBookmark(bookmark: ProtoBookmark): Bookmark {
  return {
    scheme: bookmark.scheme === "http" ? "http" : "https",
    port: bookmark.port,
    path: bookmark.path,
    icon: bookmark.icon,
    url: bookmark.url,
  };
}

function toDomainFqdn(f: FQDN): Fqdn {
  return {
    name: f.name,
    source: f.source,
    groups: [...f.groups],
    description: f.description,
    recordType: f.recordType,
    targets: [...f.targets],
    dnsResourceName: f.dnsResourceName,
    dnsResourceNamespace: f.dnsResourceNamespace,
    originRef: f.originRef ? toDomainOriginRef(f.originRef) : undefined,
    syncStatus: f.syncStatus as SyncStatus,
    portals: [...f.portals],
    bookmark: f.bookmark ? toDomainBookmark(f.bookmark) : undefined,
  };
}

export async function listFqdns(portal: string): Promise<Fqdn[]> {
  const request = create(ListFQDNsRequestSchema, {
    portal,
    namespace: "",
    source: "",
    search: "",
  });
  const response = await client.listFQDNs(request);
  return response.fqdns.map(toDomainFqdn);
}
