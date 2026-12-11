import React from "react";
import { NavLink } from "react-router-dom";

export default function Navigation({ links }) {
    return (
        <nav className="grid-navigation" aria-label="Grid navigation">
            {links.map(({ exact, href, title, icon }) => (
                <NavLink key={href} exact={exact} to={href} activeClassName="is-active">
                    <i className={`icon dripicons-${icon}`} aria-hidden="true" />
                    {title}
                </NavLink>
            ))}
        </nav>
    );
}
