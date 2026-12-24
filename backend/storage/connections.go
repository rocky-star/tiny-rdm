package storage

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"tinyrdm/backend/consts"
	"tinyrdm/backend/types"

	"gopkg.in/yaml.v3"
)

func validateGroupPath(groupPath string) error {
	if len(strings.TrimSpace(groupPath)) == 0 {
		return errors.New("group name cannot be empty")
	}
	parts := strings.Split(groupPath, consts.GROUP_SEPARATOR)
	for _, part := range parts {
		if len(strings.TrimSpace(part)) == 0 {
			return errors.New("invalid group name")
		}
		if strings.ContainsAny(part, "/\\") {
			return errors.New("group name contains illegal characters")
		}
	}
	return nil
}

func isGroupOrDescendant(groupName, targetPath string) bool {
	if len(targetPath) == 0 {
		return false
	}
	return groupName == targetPath || strings.HasPrefix(groupName, targetPath+consts.GROUP_SEPARATOR)
}

func parentGroupPath(groupPath string) string {
	idx := strings.LastIndex(groupPath, consts.GROUP_SEPARATOR)
	if idx < 0 {
		return ""
	}
	return groupPath[:idx]
}

func insertGroupNearParent(conns types.Connections, newGroup types.Connection) types.Connections {
	parent := parentGroupPath(newGroup.Name)
	if len(parent) > 0 {
		insertIdx := -1
		for i, conn := range conns {
			if conn.Type == "group" && isGroupOrDescendant(conn.Name, parent) {
				insertIdx = i
			}
		}
		if insertIdx >= 0 {
			return slices.Insert(conns, insertIdx+1, newGroup)
		}
	}
	return append(conns, newGroup)
}

type ConnectionsStorage struct {
	storage *localStorage
	mutex   sync.Mutex
}

func NewConnections() *ConnectionsStorage {
	return &ConnectionsStorage{
		storage: NewLocalStore("connections.yaml"),
	}
}

func (c *ConnectionsStorage) defaultConnections() types.Connections {
	return types.Connections{}
}

func (c *ConnectionsStorage) defaultConnectionItem() types.ConnectionConfig {
	return types.ConnectionConfig{
		Name:            "",
		Network:         "tcp",
		Addr:            "127.0.0.1",
		Port:            6379,
		Username:        "",
		Password:        "",
		DefaultFilter:   "*",
		KeySeparator:    ":",
		ConnTimeout:     60,
		ExecTimeout:     60,
		DBFilterType:    "none",
		DBFilterList:    []int{},
		LoadSize:        consts.DEFAULT_LOAD_SIZE,
		MarkColor:       "",
		RefreshInterval: 5,
		Sentinel: types.ConnectionSentinel{
			Master: "mymaster",
		},
	}
}

func (c *ConnectionsStorage) getConnections() (ret types.Connections) {
	b, err := c.storage.Load()
	ret = c.defaultConnections()
	if err != nil {
		return
	}

	if err = yaml.Unmarshal(b, &ret); err != nil {
		ret = c.defaultConnections()
		return
	}
	if len(ret) <= 0 {
		ret = c.defaultConnections()
	}
	//if !sliceutil.AnyMatch(ret, func(i int) bool {
	//	return ret[i].GroupName == ""
	//}) {
	//	ret = append(ret, c.defaultConnections()...)
	//}
	return
}

// GetConnections get all store connections from local
func (c *ConnectionsStorage) GetConnections() (ret types.Connections) {
	return c.getConnections()
}

// GetConnectionsFlat get all store connections from local flat(exclude group level)
func (c *ConnectionsStorage) GetConnectionsFlat() (ret types.Connections) {
	var flatten func(types.Connections)
	flatten = func(conns types.Connections) {
		for _, conn := range conns {
			if conn.Type == "group" {
				flatten(conn.Connections)
			} else {
				ret = append(ret, conn)
			}
		}
	}
	flatten(c.getConnections())
	return
}

// GetConnection get connection by name
func (c *ConnectionsStorage) GetConnection(name string) *types.Connection {
	conns := c.getConnections()

	var findConn func(string, string, types.Connections) *types.Connection
	findConn = func(name, groupName string, conns types.Connections) *types.Connection {
		for i, conn := range conns {
			if conn.Type != "group" {
				if conn.Name == name {
					conns[i].Group = groupName
					return &conns[i]
				}
			} else {
				if ret := findConn(name, conn.Name, conn.Connections); ret != nil {
					return ret
				}
			}
		}
		return nil
	}

	return findConn(name, "", conns)
}

// GetGroup get one connection group by name
func (c *ConnectionsStorage) GetGroup(name string) *types.Connection {
	conns := c.getConnections()

	for i, conn := range conns {
		if conn.Type == "group" && conn.Name == name {
			return &conns[i]
		}
	}
	return nil
}

func (c *ConnectionsStorage) saveConnections(conns types.Connections) error {
	b, err := yaml.Marshal(&conns)
	if err != nil {
		return err
	}
	if err = c.storage.Store(b); err != nil {
		return err
	}
	return nil
}

// CreateConnection create new connection
func (c *ConnectionsStorage) CreateConnection(param types.ConnectionConfig) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if len(param.Group) > 0 {
		if err := validateGroupPath(param.Group); err != nil {
			return err
		}
	}

	conn := c.GetConnection(param.Name)
	if conn != nil {
		return errors.New("duplicated connection name")
	}

	conns := c.getConnections()
	var group *types.Connection
	if len(param.Group) > 0 {
		for i, conn := range conns {
			if conn.Type == "group" && conn.Name == param.Group {
				group = &conns[i]
				break
			}
		}
	}
	if group != nil {
		group.Connections = append(group.Connections, types.Connection{
			ConnectionConfig: param,
		})
	} else {
		if len(param.Group) > 0 {
			// no group matched, create new group
			newGroup := types.Connection{
				ConnectionConfig: types.ConnectionConfig{
					Name: param.Group,
				},
				Type: "group",
				Connections: types.Connections{
					types.Connection{
						ConnectionConfig: param,
					},
				},
			}
			conns = insertGroupNearParent(conns, newGroup)
		} else {
			conns = append(conns, types.Connection{
				ConnectionConfig: param,
			})
		}
	}

	return c.saveConnections(conns)
}

// UpdateConnection update existing connection by name
func (c *ConnectionsStorage) UpdateConnection(name string, param types.ConnectionConfig) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if len(param.Group) > 0 {
		if err := validateGroupPath(param.Group); err != nil {
			return err
		}
	}

	conns := c.getConnections()
	var found bool
	var currentGroup string
	var checkDup func(types.Connections, string) error
	checkDup = func(list types.Connections, groupName string) error {
		for _, conn := range list {
			if conn.Type != "group" {
				if name != param.Name && conn.Name == param.Name {
					return errors.New("duplicated connection name")
				}
				if conn.Name == name && !found {
					found = true
					currentGroup = groupName
				}
			} else {
				if err := checkDup(conn.Connections, conn.Name); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := checkDup(conns, ""); err != nil {
		return err
	}
	if !found {
		return errors.New("connection not found")
	}

	if param.Group == currentGroup {
		// update in place to preserve ordering
		var updateInPlace func(types.Connections) bool
		updateInPlace = func(list types.Connections) bool {
			for i, conn := range list {
				if conn.Type != "group" {
					if conn.Name == name {
						list[i] = types.Connection{
							ConnectionConfig: param,
						}
						return true
					}
				} else if updateInPlace(conn.Connections) {
					return true
				}
			}
			return false
		}
		updateInPlace(conns)
		return c.saveConnections(conns)
	}

	// remove from old position and add to target group
	var removeFrom func(*[]types.Connection) bool
	removeFrom = func(list *[]types.Connection) bool {
		for i := range *list {
			if (*list)[i].Type != "group" {
				if (*list)[i].Name == name {
					*list = append((*list)[:i], (*list)[i+1:]...)
					return true
				}
			} else if removeFrom(&(*list)[i].Connections) {
				return true
			}
		}
		return false
	}
	removeFrom((*[]types.Connection)(&conns))

	newConn := types.Connection{
		ConnectionConfig: param,
	}
	if len(param.Group) == 0 {
		conns = append(conns, newConn)
	} else {
		var group *types.Connection
		for i := range conns {
			if conns[i].Type == "group" && conns[i].Name == param.Group {
				group = &conns[i]
				break
			}
		}
		if group != nil {
			group.Connections = append(group.Connections, newConn)
		} else {
			newGroup := types.Connection{
				ConnectionConfig: types.ConnectionConfig{
					Name: param.Group,
				},
				Type:        "group",
				Connections: types.Connections{newConn},
			}
			conns = insertGroupNearParent(conns, newGroup)
		}
	}

	return c.saveConnections(conns)
}

// DeleteConnection remove special connection
func (c *ConnectionsStorage) DeleteConnection(name string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	conns := c.getConnections()
	var updated bool
	for i, conn := range conns {
		if conn.Type == "group" {
			for j, subConn := range conn.Connections {
				if subConn.Name == name {
					conns[i].Connections = append(conns[i].Connections[:j], conns[i].Connections[j+1:]...)
					updated = true
					break
				}
			}
		} else if conn.Name == name {
			conns = append(conns[:i], conns[i+1:]...)
			updated = true
			break
		}
		if updated {
			break
		}
	}
	if !updated {
		return errors.New("no match connection")
	}
	return c.saveConnections(conns)
}

// SaveSortedConnection save connection after sort
func (c *ConnectionsStorage) SaveSortedConnection(sortedConns types.Connections) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	conns := c.GetConnectionsFlat()
	takeConn := func(name string) (types.Connection, bool) {
		idx := slices.IndexFunc(conns, func(connection types.Connection) bool {
			return connection.Name == name
		})
		if idx >= 0 {
			ret := conns[idx]
			conns = append(conns[:idx], conns[idx+1:]...)
			return ret, true
		}
		return types.Connection{}, false
	}
	seenGroups := make(map[string]struct{})
	var replaceConn func(connections types.Connections) (types.Connections, error)
	replaceConn = func(cons types.Connections) (types.Connections, error) {
		var newConns types.Connections
		for _, conn := range cons {
			if conn.Type == "group" {
				if err := validateGroupPath(conn.Name); err != nil {
					return nil, err
				}
				if _, exists := seenGroups[conn.Name]; exists {
					return nil, errors.New("duplicated group name")
				}
				seenGroups[conn.Name] = struct{}{}
				subConns, err := replaceConn(conn.Connections)
				if err != nil {
					return nil, err
				}
				newConns = append(newConns, types.Connection{
					ConnectionConfig: types.ConnectionConfig{
						Name: conn.Name,
					},
					Type:        "group",
					Connections: subConns,
				})
			} else {
				if foundConn, ok := takeConn(conn.Name); ok {
					newConns = append(newConns, foundConn)
				}
			}
		}
		return newConns, nil
	}
	nextConns, err := replaceConn(sortedConns)
	if err != nil {
		return err
	}
	return c.saveConnections(nextConns)
}

// CreateGroup create a new group (supports nested group path separated by GROUP_SEPARATOR)
func (c *ConnectionsStorage) CreateGroup(name string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if err := validateGroupPath(name); err != nil {
		return err
	}

	conns := c.getConnections()
	for _, conn := range conns {
		if conn.Type == "group" && isGroupOrDescendant(conn.Name, name) {
			return errors.New("duplicated group name")
		}
	}

	newGroup := types.Connection{
		ConnectionConfig: types.ConnectionConfig{
			Name: name,
		},
		Type: "group",
	}
	conns = insertGroupNearParent(conns, newGroup)
	return c.saveConnections(conns)
}

// RenameGroup rename group and cascade update all nested subgroups under it
func (c *ConnectionsStorage) RenameGroup(name, newName string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if err := validateGroupPath(newName); err != nil {
		return err
	}
	if name == newName {
		return nil
	}
	if isGroupOrDescendant(newName, name) {
		return errors.New("cannot move group into its own subgroup")
	}

	conns := c.getConnections()
	found := false
	for _, conn := range conns {
		if conn.Type != "group" {
			continue
		}
		if isGroupOrDescendant(conn.Name, name) {
			found = true
		} else if isGroupOrDescendant(conn.Name, newName) {
			return errors.New("duplicated group name")
		}
	}

	if !found {
		return errors.New("group not found")
	}

	for i := range conns {
		if conns[i].Type != "group" {
			continue
		}
		if conns[i].Name == name {
			conns[i].Name = newName
		} else if strings.HasPrefix(conns[i].Name, name+consts.GROUP_SEPARATOR) {
			conns[i].Name = newName + conns[i].Name[len(name):]
		}
	}
	return c.saveConnections(conns)
}

// DeleteGroup remove specified group and all nested subgroups under it
func (c *ConnectionsStorage) DeleteGroup(group string, includeConnection bool) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	conns := c.getConnections()
	var kept types.Connections
	var preservedConns types.Connections
	found := false

	for _, conn := range conns {
		if conn.Type == "group" && isGroupOrDescendant(conn.Name, group) {
			found = true
			if includeConnection {
				preservedConns = append(preservedConns, conn.Connections...)
			}
			continue
		}
		kept = append(kept, conn)
	}

	if !found {
		return errors.New("group not found")
	}

	if includeConnection && len(preservedConns) > 0 {
		parent := parentGroupPath(group)
		attached := false
		if len(parent) > 0 {
			for i := range kept {
				if kept[i].Type == "group" && kept[i].Name == parent {
					kept[i].Connections = append(kept[i].Connections, preservedConns...)
					attached = true
					break
				}
			}
		}
		if !attached {
			kept = append(kept, preservedConns...)
		}
	}

	return c.saveConnections(kept)
}

// DeleteConnections atomically removes specified connections and groups (including nested subgroups)
func (c *ConnectionsStorage) DeleteConnections(names []string, groups []string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	if len(names) == 0 && len(groups) == 0 {
		return nil
	}

	nameSet := make(map[string]struct{}, len(names))
	for _, n := range names {
		if len(n) > 0 {
			nameSet[n] = struct{}{}
		}
	}

	matchGroup := func(groupName string) bool {
		for _, g := range groups {
			if isGroupOrDescendant(groupName, g) {
				return true
			}
		}
		return false
	}

	conns := c.getConnections()
	var kept types.Connections
	updated := false

	for _, conn := range conns {
		if conn.Type == "group" {
			if matchGroup(conn.Name) {
				updated = true
				continue
			}
			var subKept types.Connections
			for _, subConn := range conn.Connections {
				if _, ok := nameSet[subConn.Name]; ok {
					updated = true
					continue
				}
				subKept = append(subKept, subConn)
			}
			conn.Connections = subKept
			kept = append(kept, conn)
		} else {
			if _, ok := nameSet[conn.Name]; ok {
				updated = true
				continue
			}
			kept = append(kept, conn)
		}
	}

	if !updated {
		return errors.New("no match connection")
	}

	return c.saveConnections(kept)
}

// FilterConnections returns a subset of connections matching the given server names and group paths
func (c *ConnectionsStorage) FilterConnections(names []string, groups []string) types.Connections {
	nameSet := make(map[string]struct{}, len(names))
	for _, n := range names {
		if len(n) > 0 {
			nameSet[n] = struct{}{}
		}
	}

	matchGroup := func(groupName string) bool {
		for _, g := range groups {
			if isGroupOrDescendant(groupName, g) {
				return true
			}
		}
		return false
	}

	conns := c.getConnections()
	var filtered types.Connections

	for _, conn := range conns {
		if conn.Type == "group" {
			if matchGroup(conn.Name) {
				filtered = append(filtered, conn)
				continue
			}
			var subFiltered types.Connections
			for _, subConn := range conn.Connections {
				if _, ok := nameSet[subConn.Name]; ok {
					subFiltered = append(subFiltered, subConn)
				}
			}
			if len(subFiltered) > 0 {
				groupCopy := conn
				groupCopy.Connections = subFiltered
				filtered = append(filtered, groupCopy)
			}
		} else {
			if _, ok := nameSet[conn.Name]; ok {
				filtered = append(filtered, conn)
			}
		}
	}

	return filtered
}
